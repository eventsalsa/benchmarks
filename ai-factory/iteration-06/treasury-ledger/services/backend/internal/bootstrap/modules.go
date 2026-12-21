package bootstrap

import (
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	expensescqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/cqrs"
	expensespersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
	expensesprojections "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/projections"
	payoutscqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/cqrs"
	payoutspersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
)

func (a *App) initHandlers(cfg Config) error {
	commandBus, err := newCommandBus(cfg.Hooks)
	if err != nil {
		return err
	}
	queryBus, err := newQueryBus()
	if err != nil {
		return err
	}
	a.commands = commandBus
	a.queries = queryBus

	rawExpenses := expensespersistence.NewEventStore()
	rawPayouts := payoutspersistence.NewEventStore()
	expensesEvents := store.EventStore(rawExpenses)
	if cfg.Hooks.WrapExpensesEventStore != nil {
		expensesEvents = cfg.Hooks.WrapExpensesEventStore(expensesEvents)
	}
	payoutsEvents := store.EventStore(rawPayouts)
	if cfg.Hooks.WrapPayoutsEventStore != nil {
		payoutsEvents = cfg.Hooks.WrapPayoutsEventStore(payoutsEvents)
	}

	var inlineProjection cqrspostgres.Projection = expensesprojections.NewExpenseSummaries()
	if cfg.Hooks.WrapExpensesInlineProjection != nil {
		inlineProjection = cfg.Hooks.WrapExpensesInlineProjection(inlineProjection)
	}

	expensesAdapter, err := expensespersistence.NewAdapter(
		a.pool,
		expensesEvents,
		[]cqrspostgres.Projection{inlineProjection},
	)
	if err != nil {
		return err
	}
	payoutsAdapter, err := payoutspersistence.NewAdapter(a.pool, payoutsEvents)
	if err != nil {
		return err
	}
	if registerErr := expensescqrs.NewHandlers(expensesAdapter).Register(commandBus); registerErr != nil {
		return registerErr
	}
	if registerErr := payoutscqrs.NewHandlers(payoutsAdapter).Register(commandBus); registerErr != nil {
		return registerErr
	}
	if registerErr := expensescqrs.RegisterQueries(queryBus, a.pool); registerErr != nil {
		return registerErr
	}
	if registerErr := payoutscqrs.RegisterQueries(queryBus, a.pool); registerErr != nil {
		return registerErr
	}

	a.rawExpenses = rawExpenses
	a.rawPayouts = rawPayouts
	return nil
}
