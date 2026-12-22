package persistence

import (
	cqrsper "eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	"treasury-ledger/backend/internal/component/expenses/domain"
)

// NewEventStore constructs the expenses PostgreSQL event store.
func NewEventStore() *storepostgres.Store {
	cfg := storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(EventsTable),
		storepostgres.WithStreamHeadsTable(StreamHeadsTable),
	)
	return storepostgres.NewStore(cfg)
}

// NewSnapshotStore constructs the expenses PostgreSQL snapshot store.
func NewSnapshotStore() *snappostgres.Store {
	cfg := snappostgres.NewStoreConfig(snappostgres.WithSnapshotsTable(SnapshotsTable))
	return snappostgres.NewStore(cfg)
}

// NewExpenseCodec constructs the eventmap-generated codec with v1 to v2 upcasting for Expense events.
func NewExpenseCodec() (cqrspostgres.EventCodec[any], error) {
	inner, err := cqrspostgres.NewEventMapCodec[any](MarshalEvent, FromESEventAs[any])
	if err != nil {
		return nil, err
	}
	return newUpcastingCodec(inner), nil
}

// NewExpenseAdapter wires the snapshotted Expense event repository with an inline projection.
func NewExpenseAdapter(
	db cqrspostgres.TxBeginner,
	eventStore *storepostgres.Store,
	snapshotStore *snappostgres.Store,
	projection cqrspostgres.Projection,
) (cqrsper.Adapter[domain.Expense, any], error) {
	codec, err := NewExpenseCodec()
	if err != nil {
		return cqrsper.Adapter[domain.Expense, any]{}, err
	}
	cfg := cqrspostgres.SnapshotAdapterConfig[domain.Expense, any]{
		Decider: cqrsper.Decider[domain.Expense, any]{
			Initial: domain.InitialExpense,
			Evolve:  domain.EvolveExpense,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:          db,
			EventStore:  eventStore,
			Reader:      eventStore,
			Codec:       codec,
			StreamType:  StreamTypeExpense,
			Projections: []cqrspostgres.Projection{projection},
		},
		Snapshot: cqrspostgres.SnapshotConfig[domain.Expense]{
			Store:         snapshotStore,
			Codec:         snapshot.JSON[domain.Expense](),
			Policy:        NewSnapshotPolicy(),
			SchemaVersion: 1,
		},
	}
	return cqrspostgres.NewSnapshotAdapter(cfg)
}
