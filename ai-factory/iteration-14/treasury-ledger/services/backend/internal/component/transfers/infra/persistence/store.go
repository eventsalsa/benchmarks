package persistence

import (
	"time"

	dlqpostgres "eventsalsa.dev/dlq/postgres"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
)

// DefaultKeyCacheTTL bounds cross-replica crypto-shredding erasure convergence per specs/infra.md.
const (
	DefaultKeyCacheTTL        = 30 * time.Second
	DefaultKeyCacheMaxEntries = 4096
)

// NewEventStore returns a schema-isolated PostgreSQL event store for transfers.
func NewEventStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(EventsTable),
		storepostgres.WithStreamHeadsTable(StreamHeadsTable),
	))
}

// NewSnapshotStore returns a schema-isolated PostgreSQL snapshot store for transfers.
func NewSnapshotStore() (*snapshotpostgres.Store, error) {
	return snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable(SnapshotsTable),
	))
}

// NewDLQ returns a schema-isolated PostgreSQL DLQ store for transfers.
func NewDLQ() (*dlqpostgres.DLQ, error) {
	return dlqpostgres.New(
		dlqpostgres.WithEntriesTable(DLQEntriesTable),
		dlqpostgres.WithArchiveTable(DLQArchiveTable),
	)
}

// EncryptionBundle groups envelope encryption runtime dependencies for transfers.
type EncryptionBundle struct {
	CachingKeyring *kek.CachingKeyring
	Envelope       *envelope.Envelope
	KeyStore       *encpostgres.Store
}

// NewEncryptionBundle builds a local AES-256-GCM keyring wrapped in a 30s CachingKeyring.
func NewEncryptionBundle(activeKeyID string, keys map[string][]byte) (*EncryptionBundle, error) {
	inner, err := local.NewKeyringFromMap(keys, activeKeyID)
	if err != nil {
		return nil, err
	}
	cached, err := kek.NewCachingKeyring(inner, kek.CacheConfig{
		TTL:        DefaultKeyCacheTTL,
		MaxEntries: DefaultKeyCacheMaxEntries,
	})
	if err != nil {
		return nil, err
	}
	env := envelope.New(cached, aesgcm.New())
	ksCfg := encpostgres.ApplyDefaults(encpostgres.Config{
		Schema: EncryptionSchema,
		Table:  EncryptionKeysTable,
	})
	ks := encpostgres.NewStore(env, ksCfg)
	return &EncryptionBundle{
		CachingKeyring: cached,
		Envelope:       env,
		KeyStore:       ks,
	}, nil
}
