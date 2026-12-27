package bootstrap

import (
	"fmt"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"

	patronspersist "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/config"
)

// NewPatronsCrypto constructs the envelope encryption, CachingKeyring, keystore, and HMAC blind-index dependencies.
func NewPatronsCrypto(cfg config.Config) (patronspersist.CryptoDeps, error) {
	baseRing, err := local.NewKeyringFromMap(cfg.KEKRing, cfg.KEKCurrentID)
	if err != nil {
		return patronspersist.CryptoDeps{}, fmt.Errorf("init kek keyring: %w", err)
	}
	cachingRing, err := kek.NewCachingKeyring(baseRing, kek.CacheConfig{
		TTL:        cfg.KEKCacheTTL,
		MaxEntries: 1024,
	})
	if err != nil {
		return patronspersist.CryptoDeps{}, fmt.Errorf("init caching keyring: %w", err)
	}
	env := envelope.New(cachingRing, aesgcm.New())
	ks := encpostgres.NewStore(env, encpostgres.Config{
		Schema: "patrons",
		Table:  "encryption_keys",
	})
	hasher, err := hash.NewHMACHasher([]byte(cfg.BlindIndexSecret.Expose()))
	if err != nil {
		return patronspersist.CryptoDeps{}, fmt.Errorf("init email blind-index hasher: %w", err)
	}
	return patronspersist.CryptoDeps{
		Envelope:   env,
		KeyStore:   ks,
		EmailHash:  hasher,
		Invalidate: cachingRing.Invalidate,
	}, nil
}
