package bootstrap

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
)

// Encryption bundles the envelope crypto engine and PostgreSQL keystore.
type Encryption struct {
	Keys    *encryptionpostgres.Store
	Env     *envelope.Envelope
	Keyring *kek.CachingKeyring
}

// NewEncryption builds the local KEK -> caching keyring -> envelope -> keystore stack.
func NewEncryption(cfg Config) (*Encryption, error) {
	if cfg.KEKID == "" || len(cfg.KEKKey) == 0 {
		return nil, errors.New("bootstrap: KEK ID and KEK key are required")
	}
	if len(cfg.HMACSecret) == 0 {
		return nil, errors.New("bootstrap: HMAC blind-index secret is required")
	}
	if bytes.Equal(cfg.HMACSecret, cfg.KEKKey) {
		return nil, errors.New("bootstrap: HMAC blind-index secret must differ from the KEK")
	}
	baseKeyring, err := local.NewKeyringFromMap(
		map[string][]byte{cfg.KEKID: cfg.KEKKey},
		cfg.KEKID,
	)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: local keyring: %w", err)
	}
	cachingKeyring, err := kek.NewCachingKeyring(baseKeyring, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: caching keyring: %w", err)
	}
	env := envelope.New(cachingKeyring, aesgcm.New())
	keys := encryptionpostgres.NewStore(env, encryptionpostgres.Config{
		Schema: "infrastructure",
		Table:  "encryption_keys",
	})
	return &Encryption{Keys: keys, Env: env, Keyring: cachingKeyring}, nil
}
