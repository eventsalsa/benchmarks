// Package persistence implements state-based PostgreSQL storage and envelope encryption for patrons.
package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
)

// KeyScope is the encryption keystore scope for erasable patron PII.
const KeyScope = "patron_pii"

// CryptoDeps bundles envelope encryption, keystore, blind index, and cache invalidation.
type CryptoDeps struct {
	Envelope   *envelope.Envelope
	KeyStore   *encpostgres.Store
	EmailHash  *hash.HMACHasher
	Invalidate func()
}

type keyRef struct {
	scope   string
	scopeID string
	version int
}

// SessionCache memoizes unwrapped DEK sessions within a single batch or query and zeros them on Close.
type SessionCache struct {
	env      *envelope.Envelope
	sessions map[keyRef]*envelope.Session
}

// NewSessionCache constructs a stack-scoped SessionCache.
func NewSessionCache(env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		env:      env,
		sessions: make(map[keyRef]*envelope.Session),
	}
}

// Open returns a cached or newly unwrapped DEK session.
func (c *SessionCache) Open(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	ref := keyRef{scope: key.Scope, scopeID: key.ScopeID, version: key.KeyVersion}
	if s, ok := c.sessions[ref]; ok {
		return s, nil
	}
	s, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[ref] = s
	return s, nil
}

// Close zeros every unwrapped DEK held in memory.
func (c *SessionCache) Close() {
	for ref, s := range c.sessions {
		s.Close()
		delete(c.sessions, ref)
	}
}

// BuildPatronAAD computes topic-independent AAD for patron contact fields.
func BuildPatronAAD(patronID string) ([]byte, error) {
	return messaging.BuildAAD(patronID, "Patron", "patrons")
}

// HashEmail returns a canonicalized HMAC blind index pointer, or nil for empty input.
func HashEmail(h *hash.HMACHasher, normalizedEmail string) *string {
	if normalizedEmail == "" {
		return nil
	}
	digest := h.Hash(normalizedEmail)
	return &digest
}

// EncryptContact encrypts email, phone, and address using the patron's active DEK.
func EncryptContact(
	ctx context.Context,
	conn pgx.Tx,
	c CryptoDeps,
	patronID, email, phone, address string,
) (emailEnc, phoneEnc, addressEnc string, err error) {
	key, err := c.KeyStore.GetActiveKey(ctx, conn, KeyScope, patronID)
	if err != nil {
		return "", "", "", err
	}
	aad, err := BuildPatronAAD(patronID)
	if err != nil {
		return "", "", "", err
	}
	sess, err := c.Envelope.OpenSession(ctx, key)
	if err != nil {
		return "", "", "", err
	}
	defer sess.Close()
	if emailEnc, err = sess.EncryptString(email, aad); err != nil {
		return "", "", "", err
	}
	if phoneEnc, err = sess.EncryptString(phone, aad); err != nil {
		return "", "", "", err
	}
	if addressEnc, err = sess.EncryptString(address, aad); err != nil {
		return "", "", "", err
	}
	return emailEnc, phoneEnc, addressEnc, nil
}

// DecryptContact decrypts contact ciphertext fields using the patron's active DEK.
// On ErrKeyNotFound (erased subject), returns empty redacted strings without error.
func DecryptContact(
	ctx context.Context,
	tx pgx.Tx,
	c CryptoDeps,
	sessions *SessionCache,
	patronID string,
	emailEnc, phoneEnc, addressEnc *string,
) (email, phone, address string, err error) {
	if emailEnc == nil && phoneEnc == nil && addressEnc == nil {
		return "", "", "", nil
	}
	key, err := c.KeyStore.GetActiveKey(ctx, tx, KeyScope, patronID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		return "", "", "", nil
	}
	if err != nil {
		return "", "", "", err
	}
	aad, err := BuildPatronAAD(patronID)
	if err != nil {
		return "", "", "", err
	}
	sess, err := sessions.Open(ctx, key)
	if err != nil {
		return "", "", "", err
	}
	if emailEnc != nil && *emailEnc != "" {
		if email, err = sess.DecryptString(*emailEnc, aad); err != nil {
			return "", "", "", err
		}
	}
	if phoneEnc != nil && *phoneEnc != "" {
		if phone, err = sess.DecryptString(*phoneEnc, aad); err != nil {
			return "", "", "", err
		}
	}
	if addressEnc != nil && *addressEnc != "" {
		if address, err = sess.DecryptString(*addressEnc, aad); err != nil {
			return "", "", "", err
		}
	}
	return email, phone, address, nil
}
