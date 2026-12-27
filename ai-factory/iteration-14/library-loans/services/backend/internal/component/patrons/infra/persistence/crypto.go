package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
)

const (
	// PatronPIIScope is the subject-scoped DEK scope for patron contact PII.
	PatronPIIScope = "patron_pii"
	// DefaultActiveKEKID identifies the active root KEK.
	DefaultActiveKEKID = "kek-v1"
)

// Crypto bundles envelope encryption, subject-scoped keystore, and HMAC blind indexing for patrons.
type Crypto struct {
	Envelope *envelope.Envelope
	KeyStore *encpostgres.Store
	Hasher   *hash.HMACHasher
}

// NewCrypto initializes AES-256-GCM envelope encryption and HMAC-SHA256 blind indexing
// from raw 32-byte KEK and blind-index keys (zero fallback defaults).
func NewCrypto(kekBytes, blindIndexKey []byte) (*Crypto, error) {
	if len(kekBytes) != 32 {
		return nil, fmt.Errorf("encryption KEK must be 32 bytes, got %d", len(kekBytes))
	}
	if len(blindIndexKey) != 32 {
		return nil, fmt.Errorf("blind index key must be 32 bytes, got %d", len(blindIndexKey))
	}
	ring, err := local.NewKeyringFromMap(map[string][]byte{
		DefaultActiveKEKID: kekBytes,
	}, DefaultActiveKEKID)
	if err != nil {
		return nil, fmt.Errorf("create local keyring: %w", err)
	}
	return NewCryptoWithKeyring(ring, blindIndexKey)
}

// NewCryptoWithKeyring builds Crypto from a caller-provided kek.Keyring.
func NewCryptoWithKeyring(ring kek.Keyring, blindIndexKey []byte) (*Crypto, error) {
	env := envelope.New(ring, aesgcm.New())
	ks := encpostgres.NewStore(env, encpostgres.Config{
		Schema: "patrons",
		Table:  "encryption_keys",
	})
	hasher, err := hash.NewHMACHasher(blindIndexKey)
	if err != nil {
		return nil, fmt.Errorf("create hmac hasher: %w", err)
	}
	return &Crypto{
		Envelope: env,
		KeyStore: ks,
		Hasher:   hasher,
	}, nil
}

// HashEmail returns the canonicalized lowercase HMAC blind index, or nil when empty.
func (c *Crypto) HashEmail(email string) *string {
	canon := strings.ToLower(strings.TrimSpace(email))
	if canon == "" {
		return nil
	}
	digest := c.Hasher.Hash(canon)
	return &digest
}

func fieldAAD(patronID, field string) ([]byte, error) {
	return messaging.BuildAAD(patronID, "patron."+field, "patrons")
}

// encryptFields encrypts email, phone, and address using the patron's active DEK.
// createKey must be true strictly during initial patron registration.
func (c *Crypto) encryptFields(
	ctx context.Context,
	tx pgx.Tx,
	patronID, email string,
	phone, address *string,
	createKey bool,
) (emailCT, phoneCT, addressCT []byte, err error) {
	var key *encryption.EncryptedKey
	if createKey {
		key, err = c.KeyStore.CreateKey(ctx, tx, PatronPIIScope, patronID)
	} else {
		key, err = c.KeyStore.GetActiveKey(ctx, tx, PatronPIIScope, patronID)
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load patron DEK: %w", err)
	}
	sess, err := c.Envelope.OpenSession(ctx, key)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open patron DEK session: %w", err)
	}
	defer sess.Close()

	emailAAD, err := fieldAAD(patronID, "email")
	if err != nil {
		return nil, nil, nil, err
	}
	emailCT, err = sess.Encrypt([]byte(email), emailAAD)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("encrypt email: %w", err)
	}
	if phone != nil {
		phoneAAD, aadErr := fieldAAD(patronID, "phone")
		if aadErr != nil {
			return nil, nil, nil, aadErr
		}
		phoneCT, err = sess.Encrypt([]byte(*phone), phoneAAD)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("encrypt phone: %w", err)
		}
	}
	if address != nil {
		addrAAD, aadErr := fieldAAD(patronID, "address")
		if aadErr != nil {
			return nil, nil, nil, aadErr
		}
		addressCT, err = sess.Encrypt([]byte(*address), addrAAD)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("encrypt address: %w", err)
		}
	}
	return emailCT, phoneCT, addressCT, nil
}

// decryptFields decrypts contact fields for a patron, returning empty/redacted values when the key is absent (erased).
func (c *Crypto) decryptFields(
	ctx context.Context,
	tx pgx.Tx,
	sessions *sessionCache,
	patronID string,
	emailCT, phoneCT, addressCT []byte,
) (email string, phone, address *string, err error) {
	if len(emailCT) == 0 && len(phoneCT) == 0 && len(addressCT) == 0 {
		return "", nil, nil, nil
	}
	key, err := c.KeyStore.GetActiveKey(ctx, tx, PatronPIIScope, patronID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		return "", nil, nil, nil
	}
	if err != nil {
		return "", nil, nil, fmt.Errorf("get patron DEK: %w", err)
	}
	sess, err := sessions.open(ctx, key)
	if err != nil {
		return "", nil, nil, fmt.Errorf("open patron DEK session: %w", err)
	}
	if len(emailCT) > 0 {
		aad, aadErr := fieldAAD(patronID, "email")
		if aadErr != nil {
			return "", nil, nil, aadErr
		}
		pt, decErr := sess.Decrypt(emailCT, aad)
		if decErr != nil {
			return "", nil, nil, fmt.Errorf("decrypt email: %w", decErr)
		}
		email = string(pt)
	}
	if len(phoneCT) > 0 {
		aad, aadErr := fieldAAD(patronID, "phone")
		if aadErr != nil {
			return "", nil, nil, aadErr
		}
		pt, decErr := sess.Decrypt(phoneCT, aad)
		if decErr != nil {
			return "", nil, nil, fmt.Errorf("decrypt phone: %w", decErr)
		}
		v := string(pt)
		phone = &v
	}
	if len(addressCT) > 0 {
		aad, aadErr := fieldAAD(patronID, "address")
		if aadErr != nil {
			return "", nil, nil, aadErr
		}
		pt, decErr := sess.Decrypt(addressCT, aad)
		if decErr != nil {
			return "", nil, nil, fmt.Errorf("decrypt address: %w", decErr)
		}
		v := string(pt)
		address = &v
	}
	return email, phone, address, nil
}

type keyRef struct {
	scope   string
	scopeID string
	version int
}

type sessionCache struct {
	env      *envelope.Envelope
	sessions map[keyRef]*envelope.Session
}

func newSessionCache(env *envelope.Envelope) *sessionCache {
	return &sessionCache{env: env, sessions: make(map[keyRef]*envelope.Session)}
}

func (sc *sessionCache) open(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	ref := keyRef{scope: key.Scope, scopeID: key.ScopeID, version: key.KeyVersion}
	if s, ok := sc.sessions[ref]; ok {
		return s, nil
	}
	s, err := sc.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	sc.sessions[ref] = s
	return s, nil
}

func (sc *sessionCache) close() {
	for ref, s := range sc.sessions {
		s.Close()
		delete(sc.sessions, ref)
	}
}
