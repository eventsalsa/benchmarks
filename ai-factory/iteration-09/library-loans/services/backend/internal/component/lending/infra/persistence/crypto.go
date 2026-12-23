package persistence

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
)

const (
	PatronContactKeyScope = "patron_contact"
	LocalKEKID            = "lending-kek-v1"
)

var (
	patronEmailAAD = []byte("lending.patron_contact.email")
	patronPhoneAAD = []byte("lending.patron_contact.phone")
)

// CryptoSuite owns the envelope encryption, keystore, caching keyring, and blind index hasher.
type CryptoSuite struct {
	Envelope *envelope.Envelope
	Keys     *encpostgres.Store
	Hasher   *hash.HMACHasher
	Keyring  *kek.CachingKeyring
}

func NewCryptoSuite(kekBase64, blindIndexKeyBase64 string) (*CryptoSuite, error) {
	kekBytes, err := decodeKey(kekBase64, "LENDING_KEK")
	if err != nil {
		return nil, err
	}
	hmacBytes, err := decodeKey(blindIndexKeyBase64, "LENDING_BLIND_INDEX_KEY")
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(kekBytes, hmacBytes) == 1 {
		return nil, fmt.Errorf("LENDING_BLIND_INDEX_KEY must be distinct from LENDING_KEK")
	}
	inner, err := local.NewKeyringFromMap(map[string][]byte{LocalKEKID: kekBytes}, LocalKEKID)
	if err != nil {
		return nil, fmt.Errorf("create local keyring: %w", err)
	}
	cached, err := kek.NewCachingKeyring(inner, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("create caching keyring: %w", err)
	}
	env := envelope.New(cached, aesgcm.New())
	return &CryptoSuite{
		Envelope: env,
		Keys:     encpostgres.NewStore(env, encpostgres.DefaultConfig()),
		Hasher:   hash.NewHMACHasher(hmacBytes),
		Keyring:  cached,
	}, nil
}

func decodeKey(encoded, envName string) ([]byte, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("%s must be valid base64: %w", envName, err)
	}
	if len(decoded) != 32 {
		return nil, fmt.Errorf("%s must decode to 32 bytes", envName)
	}
	return decoded, nil
}

func (c *CryptoSuite) CreatePatronKey(ctx context.Context, tx pgx.Tx, patronID string) (*encryption.EncryptedKey, error) {
	return c.Keys.CreateKey(ctx, tx, PatronContactKeyScope, patronID)
}

func (c *CryptoSuite) ActivePatronKey(ctx context.Context, tx pgx.Tx, patronID string) (*encryption.EncryptedKey, error) {
	return c.Keys.GetActiveKey(ctx, tx, PatronContactKeyScope, patronID)
}

func (c *CryptoSuite) DestroyPatronKeys(ctx context.Context, tx pgx.Tx, patronID string) error {
	return c.Keys.DestroyKeys(ctx, tx, PatronContactKeyScope, patronID)
}

func (c *CryptoSuite) EncryptPatronContact(ctx context.Context, key *encryption.EncryptedKey, email, phone string) ([]byte, []byte, error) {
	emailCT, err := c.Envelope.Encrypt(ctx, key, []byte(email), patronEmailAAD)
	if err != nil {
		return nil, nil, fmt.Errorf("encrypt patron email: %w", err)
	}
	phoneCT, err := c.Envelope.Encrypt(ctx, key, []byte(phone), patronPhoneAAD)
	if err != nil {
		return nil, nil, fmt.Errorf("encrypt patron phone: %w", err)
	}
	return emailCT, phoneCT, nil
}

func (c *CryptoSuite) DecryptPatronContact(ctx context.Context, key *encryption.EncryptedKey, emailCT, phoneCT []byte) (string, string, error) {
	email, err := c.decryptField(ctx, key, emailCT, patronEmailAAD)
	if err != nil {
		return "", "", fmt.Errorf("decrypt patron email: %w", err)
	}
	phone, err := c.decryptField(ctx, key, phoneCT, patronPhoneAAD)
	if err != nil {
		return "", "", fmt.Errorf("decrypt patron phone: %w", err)
	}
	return email, phone, nil
}

func (c *CryptoSuite) decryptField(ctx context.Context, key *encryption.EncryptedKey, ciphertext, aad []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	plaintext, err := c.Envelope.Decrypt(ctx, key, ciphertext, aad)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// EmailBlindIndex returns the canonical keyed blind index or empty string for empty input.
func (c *CryptoSuite) EmailBlindIndex(email string) string {
	canonical := strings.ToLower(strings.TrimSpace(email))
	if canonical == "" {
		return ""
	}
	return c.Hasher.Hash(canonical)
}

func IsMissingKeyError(err error) bool {
	return errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed)
}
