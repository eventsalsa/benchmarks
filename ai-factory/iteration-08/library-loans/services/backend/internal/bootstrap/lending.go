package bootstrap

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	keklocal "eventsalsa.dev/encryption/kek/local"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/infra/projections"
	"example.com/library-loans/services/backend/internal/component/lending/infra/reactors"
)

func newCrypto(cfg Config, pool *pgxpool.Pool) (*kek.CachingKeyring, *persistence.OutboxCrypto, error) {
	rawKEK, err := cfg.KEK()
	if err != nil {
		return nil, nil, err
	}
	innerKeyring, err := keklocal.NewKeyringFromMap(map[string][]byte{cfg.KEKID: rawKEK}, cfg.KEKID)
	if err != nil {
		return nil, nil, fmt.Errorf("create local keyring: %w", err)
	}
	cachingKeyring, err := kek.NewCachingKeyring(innerKeyring, kek.CacheConfig{
		TTL:        cfg.KEKCacheTTL,
		MaxEntries: cfg.KEKCacheMaxEntries,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create caching keyring: %w", err)
	}
	cryptoEnvelope := envelope.New(cachingKeyring, aesgcm.New())
	keyStore := encryptionpostgres.NewStore(cryptoEnvelope, encryptionpostgres.DefaultConfig())
	crypto := persistence.NewOutboxCrypto(pool, keyStore, cryptoEnvelope, cachingKeyring)
	return cachingKeyring, crypto, nil
}

func newCopyEffects(
	outboxWriter persistence.OutboxWriter,
	crypto *persistence.OutboxCrypto,
	opts Options,
) []persistence.CopyEventEffect {
	effects := []persistence.CopyEventEffect{
		projections.NewCatalogProjection(),
		projections.NewReservationProjection(),
		reactors.NewCopyRegisteredOutbox(outboxWriter),
		reactors.NewLoanReturnedLateOutbox(outboxWriter, crypto),
	}
	effects = append(effects, opts.CopyEffects...)
	return effects
}

func newLateFeeEffects(opts Options) []persistence.LateFeeEventEffect {
	effects := []persistence.LateFeeEventEffect{
		projections.NewLateFeeLedgerProjection(),
		projections.NewPatronLateFeeSummaryProjection(),
	}
	effects = append(effects, opts.LateFeeEffects...)
	return effects
}
