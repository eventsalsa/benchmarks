package persistence

import (
	"fmt"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/treasury-ledger/internal/component/ledger/domain"
)

const (
	// StreamTypeJournalEntry is the event-store stream type for JournalEntry aggregates.
	StreamTypeJournalEntry = "JournalEntry"
	// SnapshotSchemaVersionJournalEntry is the current ledger snapshot schema version.
	SnapshotSchemaVersionJournalEntry = 1
)

// Stores groups ledger event-sourcing persistence components.
type Stores struct {
	EventStore    store.EventStore
	SnapshotStore *snapshotpostgres.Store
	Adapter       persistence.Adapter[domain.JournalEntry, any]
	Codec         *EventCodec
}

// NewStores constructs the ledger event repository and snapshot adapter.
func NewStores(
	pool *pgxpool.Pool,
	eventStore store.EventStore,
	codec *EventCodec,
	projections ...cqrspostgres.Projection,
) (*Stores, error) {
	if codec == nil {
		return nil, fmt.Errorf("ledger event codec is required")
	}
	snapshotStore := snapshotpostgres.NewStore(&snapshotpostgres.StoreConfig{
		SnapshotsTable: "ledger.snapshots",
	})
	repoConfig := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  StreamTypeJournalEntry,
		Projections: projections,
	}
	adapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.JournalEntry, any]{
		Decider: persistence.Decider[domain.JournalEntry, any]{
			Initial: domain.InitialJournalEntry,
			Evolve:  domain.EvolveJournalEntry,
		},
		EventRepository: repoConfig,
		Snapshot: cqrspostgres.SnapshotConfig[domain.JournalEntry]{
			Store:  snapshotStore,
			Codec:  snapshot.JSON[domain.JournalEntry](),
			Policy: snapshot.EveryNEvents(1),
			Version: func(state domain.JournalEntry) int64 {
				return state.Version
			},
			SchemaVersion:           SnapshotSchemaVersionJournalEntry,
			FailOnCorruptSnapshot:   false,
			FailOnSnapshotSaveError: false,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create ledger snapshot adapter: %w", err)
	}
	return &Stores{
		EventStore:    eventStore,
		SnapshotStore: snapshotStore,
		Adapter:       adapter,
		Codec:         codec,
	}, nil
}
