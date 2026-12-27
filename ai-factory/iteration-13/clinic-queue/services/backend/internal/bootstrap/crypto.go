package bootstrap

import (
	"context"
	"fmt"

	"go.uber.org/fx"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"

	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/config"
)

// CryptoBundle holds initialized envelope encryption, KEK cache, blind-index hasher, and kiosk pepper hasher.
type CryptoBundle struct {
	CachingRing *kek.CachingKeyring
	Envelope    *envelope.Envelope
	EmailHasher *hash.HMACHasher
	KioskHasher *reccrypto.KioskSecretHasher
}

func newCryptoBundle(lc fx.Lifecycle, cfg config.ServerConfig) (*CryptoBundle, error) {
	innerRing, err := local.NewKeyringFromMap(cfg.KEKRing.Keys, cfg.KEKRing.CurrentID)
	if err != nil {
		return nil, fmt.Errorf("init local KEK keyring: %w", err)
	}
	cachingRing, err := kek.NewCachingKeyring(innerRing, kek.CacheConfig{
		TTL:        cfg.KeyCacheTTL,
		MaxEntries: cfg.KeyCacheMaxEntries,
	})
	if err != nil {
		return nil, fmt.Errorf("init caching KEK keyring: %w", err)
	}
	emailHasher, err := hash.NewHMACHasher([]byte(cfg.BlindIndexHMACKey.Value()))
	if err != nil {
		cachingRing.Close()
		return nil, fmt.Errorf("init blind index HMAC hasher: %w", err)
	}
	kioskHasher, err := reccrypto.NewKioskSecretHasher([]byte(cfg.KioskCredentialPepper.Value()))
	if err != nil {
		cachingRing.Close()
		return nil, fmt.Errorf("init kiosk credential hasher: %w", err)
	}
	env := envelope.New(cachingRing, aesgcm.New())

	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			cachingRing.Close()
			return nil
		},
	})
	return &CryptoBundle{
		CachingRing: cachingRing,
		Envelope:    env,
		EmailHasher: emailHasher,
		KioskHasher: kioskHasher,
	}, nil
}
