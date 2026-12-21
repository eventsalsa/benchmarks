// Package persistence implements PostgreSQL event store and event map adapters for payouts.
package persistence

import (
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
)

// StreamType identifies the Payout aggregate streams in the event store.
const StreamType = "Payout"

// NewEventStore builds the schema-qualified PostgreSQL event store for payouts.
func NewEventStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("payouts.events"),
		storepostgres.WithStreamHeadsTable("payouts.stream_heads"),
	))
}

// NewAdapter builds the event-sourced persistence adapter for Payout aggregates.
func NewAdapter(
	pool cqrspostgres.TxBeginner,
	events store.EventStore,
) (persistence.Adapter[domain.Payout, any], error) {
	codec, err := cqrspostgres.NewEventMapCodec[any](MarshalEvent, FromESEventAs[any])
	if err != nil {
		return persistence.Adapter[domain.Payout, any]{}, err
	}
	repo, err := cqrspostgres.NewEventRepository[any](cqrspostgres.EventRepositoryConfig[any]{
		DB:         pool,
		EventStore: events,
		Codec:      codec,
		StreamType: StreamType,
	})
	if err != nil {
		return persistence.Adapter[domain.Payout, any]{}, err
	}
	decider := domain.NewDecider()
	return persistence.FromEventRepository[domain.Payout, any](repo, persistence.Decider[domain.Payout, any]{
		Initial: decider.Initial,
		Evolve:  decider.Evolve,
	}), nil
}
