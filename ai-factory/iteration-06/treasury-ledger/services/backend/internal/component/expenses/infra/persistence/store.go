// Package persistence implements PostgreSQL event store, snapshot, and event map adapters for expenses.
package persistence

import (
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
)

// StreamType identifies the Expense aggregate streams in the event store.
const StreamType = "Expense"

// NewEventStore builds the schema-qualified PostgreSQL event store for expenses.
func NewEventStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("expenses.events"),
		storepostgres.WithStreamHeadsTable("expenses.stream_heads"),
	))
}

// NewSnapshotStore builds the snapshots store for expenses.
func NewSnapshotStore() *snapshotpostgres.Store {
	return snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("expenses.snapshots"),
	))
}

// NewAdapter builds the snapshotted persistence adapter for Expense aggregates.
func NewAdapter(
	pool cqrspostgres.TxBeginner,
	events store.EventStore,
	projections []cqrspostgres.Projection,
) (persistence.Adapter[domain.Expense, any], error) {
	codec, err := cqrspostgres.NewEventMapCodec[any](MarshalEvent, FromESEventAs[any])
	if err != nil {
		return persistence.Adapter[domain.Expense, any]{}, err
	}
	decider := domain.NewDecider()
	return cqrspostgres.NewSnapshotAdapter[domain.Expense, any](cqrspostgres.SnapshotAdapterConfig[domain.Expense, any]{
		Decider: persistence.Decider[domain.Expense, any]{
			Initial: decider.Initial,
			Evolve:  decider.Evolve,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:          pool,
			EventStore:  events,
			Codec:       codec,
			StreamType:  StreamType,
			Projections: projections,
		},
		Snapshot: cqrspostgres.SnapshotConfig[domain.Expense]{
			Store:         NewSnapshotStore(),
			Codec:         snapshot.JSON[domain.Expense](),
			Policy:        snapshot.EveryNEvents(domain.SnapshotEvery),
			SchemaVersion: 1,
		},
	})
}
