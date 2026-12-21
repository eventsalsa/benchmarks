package bootstrap

import (
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	expensescqrs "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/infra/cqrs"
	expensespersistence "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
	expensesprojections "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/infra/projections"
	expensesreactors "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/infra/reactors"
)

type expensesStack struct {
	commands *command.Bus
	queries  *query.Bus
	daemon   *consumer.Daemon
}

func buildExpensesStack(
	pool *pgxpool.Pool,
	publisher message.Publisher,
	opts Options,
) (*expensesStack, error) {
	rawStore := expensespersistence.NewEventStore()
	eventStore := store.EventStore(rawStore)
	if opts.WrapExpensesEventStore != nil {
		eventStore = opts.WrapExpensesEventStore(rawStore)
	}

	projection := cqrspostgres.Projection(expensesprojections.NewExpenseSummariesProjection())
	if opts.WrapExpenseInlineProjection != nil {
		projection = opts.WrapExpenseInlineProjection(projection)
	}

	adapter, err := expensespersistence.NewAdapter(pool, eventStore, []cqrspostgres.Projection{projection})
	if err != nil {
		return nil, err
	}
	commands, err := newCommandBus(expensescqrs.ClassifyError, opts.ExpensesCommandMiddlewares)
	if err != nil {
		return nil, err
	}
	expensescqrs.RegisterCommandHandlers(commands, adapter)

	queries, err := newQueryBus()
	if err != nil {
		return nil, err
	}
	expensescqrs.NewQueryHandlers(pool, expensesprojections.NewExpenseSummaryReader()).Register(queries)

	relay := consumer.Reactor(expensesreactors.NewExpenseApprovedRelay(publisher))
	if opts.WrapExpenseApprovedRelay != nil {
		relay = opts.WrapExpenseApprovedRelay(relay)
	}

	registry := consumer.NewRegistry()
	if err := registry.AddReactor(
		relay,
		consumer.OnStreamTypes(expensespersistence.StreamType),
		consumer.OnEventTypes("ExpenseApproved"),
		consumer.WithStartFromBeginning(),
	); err != nil {
		return nil, err
	}

	daemon := consumer.New(
		pool,
		rawStore,
		registry,
		consumerDaemonOptions("expenses")...,
	)

	return &expensesStack{
		commands: commands,
		queries:  queries,
		daemon:   daemon,
	}, nil
}
