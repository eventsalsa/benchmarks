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

type Crypto struct {
	CachingKeyring *kek.CachingKeyring
	Envelope       *envelope.Envelope
	KeyStore       *encpg.Store
	BlindIndex     *hash.HMACHasher
}

func NewCrypto(masterKey, bidxHMACKey []byte) (*Crypto, error) {
	innerKeyring, err := local.NewKeyringFromMap(map[string][]byte{
		"local-v1": masterKey,
	}, "local-v1")
	if err != nil {
		return nil, fmt.Errorf("init local keyring: %w", err)
	}
	cachingKeyring, err := kek.NewCachingKeyring(innerKeyring, kek.CacheConfig{
		TTL:        30 * time.Second,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("init caching keyring: %w", err)
	}
	env := envelope.New(cachingKeyring, aesgcm.New())
	keyStore := encpg.NewStore(env, encpg.DefaultConfig())
	bidx, err := hash.NewHMACHasher(bidxHMACKey)
	if err != nil {
		return nil, fmt.Errorf("init blind index hasher: %w", err)
	}
	return &Crypto{
		CachingKeyring: cachingKeyring,
		Envelope:       env,
		KeyStore:       keyStore,
		BlindIndex:     bidx,
	}, nil
}
