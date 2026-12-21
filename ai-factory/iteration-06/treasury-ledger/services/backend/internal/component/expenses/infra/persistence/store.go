// Package persistence implements PostgreSQL event store, snapshot, and event map adapters for expenses.
package persistence

import (
	"fmt"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

// StreamType identifies the Expense aggregate streams in the event store.
const StreamType = "Expense"

// SnapshotSchemaVersion is the Expense aggregate snapshot schema version.
const SnapshotSchemaVersion = 2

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
			SchemaVersion: SnapshotSchemaVersion,
		},
	})
}

// FromExpenseApproved decodes historical v1 or current v2 ExpenseApproved events to v2.
//
//nolint:gocritic // hugeParam: matches store.PersistedEvent value contract
func FromExpenseApproved(pe store.PersistedEvent) (eventsv2.ExpenseApproved, error) {
	event, err := FromESEventAs[any](pe)
	if err != nil {
		return eventsv2.ExpenseApproved{}, err
	}
	switch ev := event.(type) {
	case eventsv2.ExpenseApproved:
		return ev, nil
	case eventsv1.ExpenseApproved:
		return eventsv2.ExpenseApproved{}.UpcastFrom(ev), nil
	default:
		return eventsv2.ExpenseApproved{}, fmt.Errorf(
			"event %s v%d has type %T, want ExpenseApproved", pe.EventType, pe.EventVersion, event,
		)
	}
}
