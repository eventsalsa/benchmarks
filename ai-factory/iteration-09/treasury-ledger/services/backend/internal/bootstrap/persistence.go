package bootstrap

import (
	"context"
	"encoding/base64"
	"fmt"
	"time"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5/pgxpool"

	compliancepersistence "example.com/treasury-ledger/internal/component/compliance/infra/persistence"
	complianceprojections "example.com/treasury-ledger/internal/component/compliance/infra/projections"
	ledgerpersistence "example.com/treasury-ledger/internal/component/ledger/infra/persistence"
	ledgerprojections "example.com/treasury-ledger/internal/component/ledger/infra/projections"
	transferpersistence "example.com/treasury-ledger/internal/component/transfers/infra/persistence"
	transfersprojections "example.com/treasury-ledger/internal/component/transfers/infra/projections"
)

const (
	keyringCacheTTL        = 5 * time.Minute
	keyringCacheMaxEntries = 1000
)

type core struct {
	pool             *pgxpool.Pool
	keyring          *kek.CachingKeyring
	transferRaw      *storepostgres.Store
	transferStores   *transferpersistence.Stores
	ledgerStores     *ledgerpersistence.Stores
	complianceRaw    *storepostgres.Store
	complianceStores *compliancepersistence.Stores
	keyStore         *encryptionpostgres.Store
}

func buildCore(ctx context.Context, cfg Config, hooks Hooks) (*core, error) {
	pool, err := NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	result := &core{pool: pool}
	success := false
	defer func() {
		if !success {
			result.close()
		}
	}()

	rawKEK, err := base64.StdEncoding.DecodeString(cfg.KEKBase64)
	if err != nil {
		return nil, fmt.Errorf("decode KEK: %w", err)
	}
	baseKeyring, err := local.NewKeyringFromMap(map[string][]byte{cfg.KEKID: rawKEK}, cfg.KEKID)
	if err != nil {
		return nil, fmt.Errorf("create local keyring: %w", err)
	}
	cachingKeyring, err := kek.NewCachingKeyring(baseKeyring, kek.CacheConfig{TTL: keyringCacheTTL, MaxEntries: keyringCacheMaxEntries})
	if err != nil {
		return nil, fmt.Errorf("create caching keyring: %w", err)
	}
	result.keyring = cachingKeyring

	env := envelope.New(cachingKeyring, aesgcm.New())
	keyStore := encryptionpostgres.NewStore(env, encryptionpostgres.Config{Schema: "transfers", Table: "encryption_keys"})
	result.keyStore = keyStore

	transferRawStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "transfers.events",
		StreamHeadsTable: "transfers.stream_heads",
	})
	ledgerRawStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "ledger.events",
		StreamHeadsTable: "ledger.stream_heads",
	})
	complianceRawStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "compliance.events",
		StreamHeadsTable: "compliance.stream_heads",
	})
	result.transferRaw = transferRawStore
	result.complianceRaw = complianceRawStore

	transferEventStoreAdapter := storeEventStore(transferRawStore, hooks.TransferEventStore)
	ledgerEventStoreAdapter := storeEventStore(ledgerRawStore, hooks.LedgerEventStore)
	complianceEventStoreAdapter := storeEventStore(complianceRawStore, hooks.ComplianceEventStore)

	transferCodec, err := transferpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		return nil, err
	}
	ledgerCodec, err := ledgerpersistence.NewEventCodec()
	if err != nil {
		return nil, err
	}
	complianceCodec, err := compliancepersistence.NewEventCodec()
	if err != nil {
		return nil, err
	}

	transferSummaryProjection := cqrspostgres.Projection(transfersprojections.NewTransferSummaries(transferCodec))
	if hooks.TransferProjection != nil {
		transferSummaryProjection = hooks.TransferProjection(transferSummaryProjection)
	}
	ledgerPostingProjection := cqrspostgres.Projection(ledgerprojections.NewLedgerPostings(ledgerCodec))
	if hooks.LedgerPostingsProjection != nil {
		ledgerPostingProjection = hooks.LedgerPostingsProjection(ledgerPostingProjection)
	}
	ledgerBalanceProjection := cqrspostgres.Projection(ledgerprojections.NewAccountBalances(ledgerCodec))
	if hooks.LedgerBalancesProjection != nil {
		ledgerBalanceProjection = hooks.LedgerBalancesProjection(ledgerBalanceProjection)
	}
	complianceReviewProjection := cqrspostgres.Projection(complianceprojections.NewComplianceReviews(complianceCodec))
	if hooks.ComplianceProjection != nil {
		complianceReviewProjection = hooks.ComplianceProjection(complianceReviewProjection)
	}

	transferStores, err := transferpersistence.NewStores(pool, transferEventStoreAdapter, keyStore, env, transferSummaryProjection)
	if err != nil {
		return nil, err
	}
	ledgerStores, err := ledgerpersistence.NewStores(pool, ledgerEventStoreAdapter, ledgerCodec, ledgerPostingProjection, ledgerBalanceProjection)
	if err != nil {
		return nil, err
	}
	complianceStores, err := compliancepersistence.NewStores(pool, complianceEventStoreAdapter, complianceCodec, complianceReviewProjection)
	if err != nil {
		return nil, err
	}
	result.transferStores = transferStores
	result.ledgerStores = ledgerStores
	result.complianceStores = complianceStores

	success = true
	return result, nil
}

func storeEventStore(raw *storepostgres.Store, decorate func(store.EventStore) store.EventStore) store.EventStore {
	var eventStore store.EventStore = raw
	if decorate != nil {
		eventStore = decorate(raw)
	}
	return eventStore
}

func (c *core) close() {
	if c == nil {
		return
	}
	if c.keyring != nil {
		c.keyring.Close()
		c.keyring = nil
	}
	if c.pool != nil {
		c.pool.Close()
		c.pool = nil
	}
}
