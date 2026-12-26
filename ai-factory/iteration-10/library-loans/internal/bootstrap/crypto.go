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
	Keyring  *kek.CachingKeyring
	Envelope *envelope.Envelope
	KeyStore *encpg.Store
	Hasher   *hash.HMACHasher
}

func NewCrypto(kekID string, kekKey, hmacSecret []byte) (*Crypto, error) {
	if len(kekKey) != 32 {
		return nil, fmt.Errorf("KEK key must be 32 bytes")
	}
	if len(hmacSecret) == 0 {
		return nil, fmt.Errorf("email HMAC secret is required")
	}
	inner, err := local.NewKeyringFromMap(map[string][]byte{kekID: kekKey}, kekID)
	if err != nil {
		return nil, fmt.Errorf("create local keyring: %w", err)
	}
	caching, err := kek.NewCachingKeyring(inner, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("create caching keyring: %w", err)
	}
	env := envelope.New(caching, aesgcm.New())
	keyStore := encpg.NewStore(env, encpg.DefaultConfig())
	hasher, err := hash.NewHMACHasher(hmacSecret)
	if err != nil {
		return nil, fmt.Errorf("create hmac hasher: %w", err)
	}
	return &Crypto{
		Keyring:  caching,
		Envelope: env,
		KeyStore: keyStore,
		Hasher:   hasher,
	}, nil
}
