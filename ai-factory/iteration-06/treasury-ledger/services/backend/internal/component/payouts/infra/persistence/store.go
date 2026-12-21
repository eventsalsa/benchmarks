// Package persistence implements PostgreSQL event store and event map adapters for payouts.
package persistence

import (
	"fmt"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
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

// FromPayoutQueued decodes historical v1 or current v2 PayoutQueued events to v2.
//
//nolint:gocritic // hugeParam: matches store.PersistedEvent value contract
func FromPayoutQueued(pe store.PersistedEvent) (eventsv2.PayoutQueued, error) {
	event, err := FromESEventAs[any](pe)
	if err != nil {
		return eventsv2.PayoutQueued{}, err
	}
	switch ev := event.(type) {
	case eventsv2.PayoutQueued:
		return ev, nil
	case eventsv1.PayoutQueued:
		return eventsv2.PayoutQueued{}.UpcastFrom(ev), nil
	default:
		return eventsv2.PayoutQueued{}, fmt.Errorf(
			"event %s v%d has type %T, want PayoutQueued", pe.EventType, pe.EventVersion, event,
		)
	}
}
