package persistence

import (
	"fmt"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/treasury-ledger/internal/component/transfers/domain"
)

const (
	// StreamTypeTransfer is the event-store stream type for Transfer aggregates.
	StreamTypeTransfer = "Transfer"
	// SnapshotSchemaVersionTransfer is the current transfer snapshot schema version.
	SnapshotSchemaVersionTransfer = 1
)

// Stores groups transfers event-sourcing persistence components.
type Stores struct {
	EventStore    store.EventStore
	SnapshotStore *snapshotpostgres.Store
	EventRepo     *cqrspostgres.EventRepository[any]
	Adapter       persistence.Adapter[domain.Transfer, any]
	Codec         *EventCodec
}

// NewStores constructs the transfers event repository and snapshot adapter.
func NewStores(
	pool *pgxpool.Pool,
	eventStore store.EventStore,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	projections ...cqrspostgres.Projection,
) (*Stores, error) {
	codec, err := NewEventCodec(keys, env)
	if err != nil {
		return nil, err
	}
	snapshotStore := snapshotpostgres.NewStore(&snapshotpostgres.StoreConfig{
		SnapshotsTable: "transfers.snapshots",
	})
	repoConfig := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  StreamTypeTransfer,
		Projections: projections,
	}
	eventRepo, err := cqrspostgres.NewEventRepository(repoConfig)
	if err != nil {
		return nil, fmt.Errorf("create transfers event repository: %w", err)
	}
	adapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.Transfer, any]{
		Decider: persistence.Decider[domain.Transfer, any]{
			Initial: domain.InitialTransfer,
			Evolve:  domain.EvolveTransfer,
		},
		EventRepository: repoConfig,
		Snapshot: cqrspostgres.SnapshotConfig[domain.Transfer]{
			Store:  snapshotStore,
			Codec:  snapshot.JSON[domain.Transfer](),
			Policy: snapshot.EveryNEvents(2),
			Version: func(state domain.Transfer) int64 {
				return state.Version
			},
			Transformers:            NewTransferSnapshotTransformers(keys, env),
			SchemaVersion:           SnapshotSchemaVersionTransfer,
			FailOnCorruptSnapshot:   false,
			FailOnSnapshotSaveError: false,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create transfers snapshot adapter: %w", err)
	}
	return &Stores{
		EventStore:    eventStore,
		SnapshotStore: snapshotStore,
		EventRepo:     eventRepo,
		Adapter:       adapter,
		Codec:         codec,
	}, nil
}
