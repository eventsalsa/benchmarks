package bootstrap

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"

	expensescqrs "treasury-ledger/backend/internal/component/expenses/infra/cqrs"
	expensespersistence "treasury-ledger/backend/internal/component/expenses/infra/persistence"
	"treasury-ledger/backend/internal/component/expenses/infra/projections"
	"treasury-ledger/backend/internal/component/expenses/infra/reactors"
)

const (
	expensesConsumerInstancesTable   = "expenses.consumer_instances"
	expensesConsumerAssignmentsTable = "expenses.consumer_assignments"
	expensesConsumerCheckpointsTable = "expenses.consumer_checkpoints"
	expensesConsumerLeaderLeases     = "expenses.consumer_leader_leases"
)

type expensesModule struct {
	daemon *consumer.Daemon
}

func setupExpensesModule(
	pool *pgxpool.Pool,
	publisher message.Publisher,
	cmdBus *command.Bus,
	queryBus *query.Bus,
	storeLogger store.Logger,
	observer consumer.Observer,
) (*expensesModule, error) {
	eventStore := expensespersistence.NewEventStore()
	snapshotStore := expensespersistence.NewSnapshotStore()

	adapter, err := expensespersistence.NewExpenseAdapter(
		pool,
		eventStore,
		snapshotStore,
		projections.ExpenseSummaries{},
	)
	if err != nil {
		return nil, fmt.Errorf("expenses adapter: %w", err)
	}
	if err := expensescqrs.RegisterCommands(cmdBus, adapter); err != nil {
		return nil, fmt.Errorf("expenses commands: %w", err)
	}
	if err := expensescqrs.RegisterQueries(queryBus, pool); err != nil {
		return nil, fmt.Errorf("expenses queries: %w", err)
	}

	relay := reactors.NewExpenseApprovedRelay(publisher)
	registry := consumer.NewRegistry()
	if err := registry.AddReactor(
		relay,
		consumer.OnStreamTypes(expensespersistence.StreamTypeExpense),
		consumer.OnEventTypes("ExpenseApproved"),
		consumer.WithPoisonHandler(newPoisonHandler(storeLogger)),
	); err != nil {
		return nil, fmt.Errorf("register expense approval relay: %w", err)
	}

	daemon := consumer.New(
		pool,
		eventStore,
		registry,
		consumer.WithLogger(storeLogger),
		consumer.WithObserver(observer),
		consumer.WithInstancesTable(expensesConsumerInstancesTable),
		consumer.WithAssignmentsTable(expensesConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(expensesConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(expensesConsumerLeaderLeases),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
	)
	return &expensesModule{daemon: daemon}, nil
}

func newPoisonHandler(logger store.Logger) consumer.PoisonHandler {
	return func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		logger.Error(
			ctx,
			"consumer poison batch recorded",
			"handler_name", handlerName,
			"event_count", len(events),
			"cause", cause,
		)
		return nil
	}
}
