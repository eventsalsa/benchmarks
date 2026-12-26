package bootstrap

import (
	"fmt"
	"time"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpg "eventsalsa.dev/encryption/postgres"
)

type EncryptionComponents struct {
	CachingKeyring *kek.CachingKeyring
	Envelope       *envelope.Envelope
	KeyStore       *encpg.Store
	EmailHasher    *hash.HMACHasher
}

func NewEncryption(cfg Config) (*EncryptionComponents, error) {
	inner, err := local.NewKeyringFromMap(map[string][]byte{
		cfg.PatronKEKID: cfg.PatronKEK,
	}, cfg.PatronKEKID)
	if err != nil {
		return nil, fmt.Errorf("create local keyring: %w", err)
	}
	caching, err := kek.NewCachingKeyring(inner, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1000,
	})
	if err != nil {
		return nil, fmt.Errorf("create caching keyring: %w", err)
	}
	env := envelope.New(caching, aesgcm.New())
	ks := encpg.NewStore(env, encpg.DefaultConfig())

	hasher, err := hash.NewHMACHasher(cfg.PatronEmailHMACSecret)
	if err != nil {
		return nil, fmt.Errorf("create email hmac hasher: %w", err)
	}
	return &EncryptionComponents{
		CachingKeyring: caching,
		Envelope:       env,
		KeyStore:       ks,
		EmailHasher:    hasher,
	}, nil
}
