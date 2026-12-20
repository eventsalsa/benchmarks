package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	expensecqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/cqrs"
	expenserepo "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/persistence"
	expenseprojections "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/projections"
	expensereactors "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/reactors"
	reimbursementcqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/cqrs"
	reimbursementgateways "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/gateways"
	reimbursementmessaging "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/messaging"
	reimbursementrepo "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/persistence"
	reimbursementprojections "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/projections"
	reimbursementreactors "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/reactors"
	reimbursementsubscribers "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/subscribers"
)

const (
	expenseEventsTable       = "expense.events"
	expenseStreamHeadsTable  = "expense.stream_heads"
	reimbursementEventsTable = "reimbursement.events"
	reimbursementStreamHeads = "reimbursement.stream_heads"
	expenseInstancesTable    = "expense.consumer_instances"
	expenseAssignmentsTable  = "expense.consumer_assignments"
	expenseCheckpointsTable  = "expense.consumer_checkpoints"
	expenseLeaderLeasesTable = "expense.consumer_leader_leases"
	reimbInstancesTable      = "reimbursement.consumer_instances"
	reimbAssignmentsTable    = "reimbursement.consumer_assignments"
	reimbCheckpointsTable    = "reimbursement.consumer_checkpoints"
	reimbLeaderLeasesTable   = "reimbursement.consumer_leader_leases"
	expenseApprovedEventType = "ExpenseApproved"
	payoutRequestedEventType = "PayoutRequested"
	defaultHTTPTimeout       = 5 * time.Second
	daemonPollInterval       = 25 * time.Millisecond
	daemonMaxPollInterval    = 150 * time.Millisecond
	daemonDispatcherInterval = 25 * time.Millisecond
	daemonRebalanceInterval  = 100 * time.Millisecond
	daemonHeartbeatInterval  = 500 * time.Millisecond
	daemonHeartbeatTimeout   = 5 * time.Second
	consumerMaxRetries       = 3
	reimbursementStreamType  = "reimbursement"
	expenseStreamType        = "expense"
)

type Options struct {
	DSN               string
	BankPayoutBaseURL string
	PoolMaxConns      int32
	Clock             func() time.Time
	HTTPClient        *http.Client

	CommandInnerMiddlewares []command.Middleware

	WrapExpenseStore                  func(store.EventStore) store.EventStore
	WrapExpenseInlineProjection       func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapExpenseRelay                  func(consumer.Reactor) consumer.Reactor
	WrapReimbursementStore            func(store.EventStore) store.EventStore
	WrapReimbursementInlineProjection func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapBankPayoutReactor             func(consumer.Reactor) consumer.Reactor
	WrapPublisher                     func(message.Publisher) message.Publisher
	WrapSubscriberHandler             func(message.NoPublishHandlerFunc) message.NoPublishHandlerFunc
}

type wired struct {
	commandBus   *command.Bus
	queryBus     *query.Bus
	router       *message.Router
	daemons      []*consumer.Daemon
	rawPublisher *gochannel.GoChannel
}

func withDefaults(opts Options) Options {
	if opts.PoolMaxConns <= 0 {
		opts.PoolMaxConns = defaultPoolMaxConns
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return opts
}

func wireModules(ctx context.Context, opts Options, pool *pgxpool.Pool) (*wired, error) {
	expenseRawStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(expenseEventsTable),
		storepostgres.WithStreamHeadsTable(expenseStreamHeadsTable),
	))
	reimbursementRawStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(reimbursementEventsTable),
		storepostgres.WithStreamHeadsTable(reimbursementStreamHeads),
	))

	expenseRepoStore := store.EventStore(expenseRawStore)
	if opts.WrapExpenseStore != nil {
		expenseRepoStore = opts.WrapExpenseStore(expenseRepoStore)
	}
	reimbursementRepoStore := store.EventStore(reimbursementRawStore)
	if opts.WrapReimbursementStore != nil {
		reimbursementRepoStore = opts.WrapReimbursementStore(reimbursementRepoStore)
	}

	expenseProjection := cqrspostgres.Projection(expenseprojections.NewExpenseSummaries())
	if opts.WrapExpenseInlineProjection != nil {
		expenseProjection = opts.WrapExpenseInlineProjection(expenseProjection)
	}
	reimbursementProjection := cqrspostgres.Projection(reimbursementprojections.NewReimbursementSummaries())
	if opts.WrapReimbursementInlineProjection != nil {
		reimbursementProjection = opts.WrapReimbursementInlineProjection(reimbursementProjection)
	}

	expenseRepository, err := expenserepo.NewRepository(pool, expenseRepoStore, expenseProjection)
	if err != nil {
		return nil, fmt.Errorf("wire expense repository: %w", err)
	}
	reimbursementRepository, err := reimbursementrepo.NewRepository(pool, reimbursementRepoStore, reimbursementProjection)
	if err != nil {
		return nil, fmt.Errorf("wire reimbursement repository: %w", err)
	}

	commandBus, err := newCommandBus(opts.CommandInnerMiddlewares...)
	if err != nil {
		return nil, fmt.Errorf("create command bus: %w", err)
	}
	queryBus, err := newQueryBus()
	if err != nil {
		return nil, fmt.Errorf("create query bus: %w", err)
	}
	if err := expensecqrs.RegisterCommands(commandBus, expenseRepository.Adapter(), opts.Clock); err != nil {
		return nil, fmt.Errorf("register expense commands: %w", err)
	}
	if err := reimbursementcqrs.RegisterCommands(commandBus, reimbursementRepository.Adapter()); err != nil {
		return nil, fmt.Errorf("register reimbursement commands: %w", err)
	}
	if err := expensecqrs.RegisterQueries(queryBus, pool, expenseprojections.GetExpense); err != nil {
		return nil, fmt.Errorf("register expense queries: %w", err)
	}
	if err := reimbursementcqrs.RegisterQueries(queryBus, pool, reimbursementprojections.GetReimbursement); err != nil {
		return nil, fmt.Errorf("register reimbursement queries: %w", err)
	}

	rawPublisher := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: 1024,
		Persistent:          true,
	}, watermill.NopLogger{})
	var publisher message.Publisher = rawPublisher
	if opts.WrapPublisher != nil {
		publisher = opts.WrapPublisher(publisher)
	}

	relay := consumer.Reactor(expensereactors.NewExpenseApprovedRelay(publisher))
	if opts.WrapExpenseRelay != nil {
		relay = opts.WrapExpenseRelay(relay)
	}

	gateway := reimbursementgateways.NewBankPayoutGateway(opts.HTTPClient, opts.BankPayoutBaseURL)
	bankPayoutReactor := consumer.Reactor(reimbursementreactors.NewBankPayoutReactor(gateway.Transfer, commandBus, opts.Clock))
	if opts.WrapBankPayoutReactor != nil {
		bankPayoutReactor = opts.WrapBankPayoutReactor(bankPayoutReactor)
	}

	subscriber := reimbursementsubscribers.NewExpenseApprovedSubscriber(commandBus)
	subscriberHandler := message.NoPublishHandlerFunc(subscriber.Handle)
	if opts.WrapSubscriberHandler != nil {
		subscriberHandler = opts.WrapSubscriberHandler(subscriberHandler)
	}
	router, err := reimbursementmessaging.NewRouter(publisher, rawPublisher, subscriberHandler)
	if err != nil {
		return nil, fmt.Errorf("create watermill router: %w", err)
	}

	expenseRegistry := consumer.NewRegistry()
	if err := expenseRegistry.AddReactor(
		relay,
		consumer.OnStreamTypes(expenseStreamType),
		consumer.OnEventTypes(expenseApprovedEventType),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(consumerMaxRetries),
		consumer.WithPoisonHandler(discardPoison),
	); err != nil {
		return nil, fmt.Errorf("register expense relay: %w", err)
	}

	reimbursementRegistry := consumer.NewRegistry()
	if err := reimbursementRegistry.AddReactor(
		bankPayoutReactor,
		consumer.OnStreamTypes(reimbursementStreamType),
		consumer.OnEventTypes(payoutRequestedEventType),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(consumerMaxRetries),
		consumer.WithPoisonHandler(discardPoison),
	); err != nil {
		return nil, fmt.Errorf("register bank payout reactor: %w", err)
	}

	expenseDaemon := consumer.New(
		pool,
		expenseRawStore,
		expenseRegistry,
		expenseDaemonOptions()...,
	)
	reimbursementDaemon := consumer.New(
		pool,
		reimbursementRawStore,
		reimbursementRegistry,
		reimbursementDaemonOptions()...,
	)

	return &wired{
		commandBus:   commandBus,
		queryBus:     queryBus,
		router:       router,
		daemons:      []*consumer.Daemon{expenseDaemon, reimbursementDaemon},
		rawPublisher: rawPublisher,
	}, nil
}

func baseDaemonOptions() []consumer.Option {
	return []consumer.Option{
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(daemonPollInterval),
		consumer.WithMaxPollInterval(daemonMaxPollInterval),
		consumer.WithDispatcherInterval(daemonDispatcherInterval),
		consumer.WithRebalanceInterval(daemonRebalanceInterval),
		consumer.WithHeartbeatInterval(daemonHeartbeatInterval),
		consumer.WithHeartbeatTimeout(daemonHeartbeatTimeout),
	}
}

func expenseDaemonOptions() []consumer.Option {
	opts := []consumer.Option{
		consumer.WithInstancesTable(expenseInstancesTable),
		consumer.WithAssignmentsTable(expenseAssignmentsTable),
		consumer.WithCheckpointsTable(expenseCheckpointsTable),
		consumer.WithLeaderLeasesTable(expenseLeaderLeasesTable),
	}
	return append(baseDaemonOptions(), opts...)
}

func reimbursementDaemonOptions() []consumer.Option {
	opts := []consumer.Option{
		consumer.WithInstancesTable(reimbInstancesTable),
		consumer.WithAssignmentsTable(reimbAssignmentsTable),
		consumer.WithCheckpointsTable(reimbCheckpointsTable),
		consumer.WithLeaderLeasesTable(reimbLeaderLeasesTable),
	}
	return append(baseDaemonOptions(), opts...)
}

func discardPoison(_ context.Context, _ string, _ []store.PersistedEvent, _ error) error {
	return nil
}
