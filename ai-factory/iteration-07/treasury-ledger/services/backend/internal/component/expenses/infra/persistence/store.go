package persistence

import (
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain"
)

const (
	// StreamType identifies Expense aggregate streams.
	StreamType = "Expense"
	// SnapshotSchemaVersion is the active Expense snapshot payload schema.
	SnapshotSchemaVersion = 1
)

// NewEventStore builds the schema-qualified Expense event store.
func NewEventStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("expenses.events"),
		storepostgres.WithStreamHeadsTable("expenses.stream_heads"),
	))
}

// NewSnapshotStore builds the schema-qualified Expense snapshot store.
func NewSnapshotStore() *snapshotpostgres.Store {
	return snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("expenses.snapshots"),
	))
}

// NewAdapter wires the Expense Event-Sourced snapshot adapter alongside inline projections.
func NewAdapter(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	projections []cqrspostgres.Projection,
) (persistence.Adapter[domain.Expense, domain.Event], error) {
	codec, err := cqrspostgres.NewEventMapCodec[domain.Event](
		MarshalEvent,
		func(pe store.PersistedEvent) (domain.Event, error) {
			return DecodeEvent(pe)
		},
	)
	if err != nil {
		return persistence.Adapter[domain.Expense, domain.Event]{}, err
	}

	return cqrspostgres.NewSnapshotAdapter[domain.Expense, domain.Event](
		cqrspostgres.SnapshotAdapterConfig[domain.Expense, domain.Event]{
			Decider: persistence.Decider[domain.Expense, domain.Event]{
				Initial: domain.Initial,
				Evolve:  domain.Evolve,
			},
			EventRepository: cqrspostgres.EventRepositoryConfig[domain.Event]{
				DB:          db,
				EventStore:  eventStore,
				Codec:       codec,
				StreamType:  StreamType,
				Projections: projections,
			},
			Snapshot: cqrspostgres.SnapshotConfig[domain.Expense]{
				Store:         NewSnapshotStore(),
				Codec:         snapshot.JSON[domain.Expense](),
				Policy:        snapshot.EveryNEvents(domain.SnapshotEvery),
				SchemaVersion: SnapshotSchemaVersion,
			},
		},
	)
}
