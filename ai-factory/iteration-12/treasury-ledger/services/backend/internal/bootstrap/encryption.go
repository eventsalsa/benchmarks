package bootstrap

import (
	"encoding/base64"
	"fmt"
	"time"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
)

// NewEncryption initializes the envelope encryption stack with a caching keyring
// (5m TTL, max 1024 entries) and the shared PostgreSQL keystore.
func NewEncryption(kekID, kekBase64 string) (*envelope.Envelope, *encpostgres.Store, error) {
	rawKey, err := base64.StdEncoding.DecodeString(kekBase64)
	if err != nil {
		return nil, nil, fmt.Errorf("decode TREASURY_KEK_BASE64: %w", err)
	}
	if len(rawKey) != 32 {
		return nil, nil, fmt.Errorf("TREASURY_KEK_BASE64 must decode to 32 bytes, got %d", len(rawKey))
	}

	ring, err := local.NewKeyringFromMap(map[string][]byte{kekID: rawKey}, kekID)
	if err != nil {
		return nil, nil, fmt.Errorf("create local keyring: %w", err)
	}
	cachedRing, err := kek.NewCachingKeyring(ring, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create caching keyring: %w", err)
	}

	env := envelope.New(cachedRing, aesgcm.New())
	keyStore := encpostgres.NewStore(env, encpostgres.Config{
		Schema: "infrastructure",
		Table:  "encryption_keys",
	})
	return env, keyStore, nil
}
