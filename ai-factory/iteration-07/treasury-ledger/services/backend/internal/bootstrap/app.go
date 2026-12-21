package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/messaging"
)

// DeadLetter captures one dead-lettered consumer event delivered to the poison handler.
type DeadLetter struct {
	HandlerName string
	Events      []store.PersistedEvent
	Cause       error
}

// HandlerDeps carries the buses and middleware hooks used to build the HTTP edge.
type HandlerDeps struct {
	ExpensesCommands   *command.Bus
	ExpensesQueries    *query.Bus
	PayoutsCommands    *command.Bus
	PayoutsQueries     *query.Bus
	BankWebhookSecret  []byte
	WrapHTTPHandler    func(http.Handler) http.Handler
	WrapWebhookHandler func(http.Handler) http.Handler
}

// Options configures the treasury-ledger application and its optional test hooks.
type Options struct {
	DSN                                  string
	GatewayBaseURL                       string
	BankWebhookSecret                    []byte
	GatewayHTTPClient                    *http.Client
	ExpensesCommandMiddlewares           []command.Middleware
	PayoutsCommandMiddlewares            []command.Middleware
	WrapExpensesEventStore               func(store.EventStore) store.EventStore
	WrapPayoutsEventStore                func(store.EventStore) store.EventStore
	WrapExpenseInlineProjection          func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapPayoutLedgerProjection           func(consumer.TxProjection) consumer.TxProjection
	WrapExpenseApprovedRelay             func(consumer.Reactor) consumer.Reactor
	WrapBankPayoutPolicy                 func(consumer.Reactor) consumer.Reactor
	WrapPayoutRecoveryPolicy             func(consumer.Reactor) consumer.Reactor
	WrapRelayPublisher                   func(message.Publisher) message.Publisher
	WrapExpenseApprovedSubscriberHandler func(messaging.SubscriberHandler) messaging.SubscriberHandler
	WrapHTTPHandler                      func(http.Handler) http.Handler
	WrapWebhookHandler                   func(http.Handler) http.Handler
	BuildHTTPHandler                     func(HandlerDeps) http.Handler
	OnDeadLetter                         func(DeadLetter)
}

// App owns the database pool, consumer daemons, Watermill router, and HTTP handler.
type App struct {
	pool    *pgxpool.Pool
	handler http.Handler
	daemons []*consumer.Daemon
	routers []*message.Router
	errCh   chan error
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// New constructs the complete modular monolith wiring without starting background loops.
func New(ctx context.Context, opts Options) (*App, error) {
	pool, err := newPool(ctx, opts.DSN)
	if err != nil {
		return nil, err
	}

	transport := messaging.NewTransport()
	rawPublisher := message.Publisher(transport)
	relayPublisher := rawPublisher
	if opts.WrapRelayPublisher != nil {
		relayPublisher = opts.WrapRelayPublisher(rawPublisher)
	}

	expensesStack, err := buildExpensesStack(pool, relayPublisher, opts)
	if err != nil {
		pool.Close()
		return nil, err
	}
	payoutsStack, err := buildPayoutsStack(pool, rawPublisher, transport, opts)
	if err != nil {
		pool.Close()
		return nil, err
	}

	deps := HandlerDeps{
		ExpensesCommands:   expensesStack.commands,
		ExpensesQueries:    expensesStack.queries,
		PayoutsCommands:    payoutsStack.commands,
		PayoutsQueries:     payoutsStack.queries,
		BankWebhookSecret:  opts.BankWebhookSecret,
		WrapHTTPHandler:    opts.WrapHTTPHandler,
		WrapWebhookHandler: opts.WrapWebhookHandler,
	}

	daemons := append([]*consumer.Daemon{expensesStack.daemon}, payoutsStack.daemons...)
	return &App{
		pool:    pool,
		handler: opts.BuildHTTPHandler(deps),
		daemons: daemons,
		routers: []*message.Router{payoutsStack.router},
		errCh:   make(chan error, 1),
	}, nil
}

// Handler returns the wired HTTP handler.
func (a *App) Handler() http.Handler {
	return a.handler
}

// Start launches the Watermill router and all consumer daemons.
func (a *App) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel

	for _, router := range a.routers {
		router := router
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			a.report(router.Run(runCtx))
		}()
	}
	for _, daemon := range a.daemons {
		daemon := daemon
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			a.report(daemon.Start(runCtx))
		}()
	}
	return nil
}

// WaitReady waits for the router to run and every consumer daemon to finish initialization.
func (a *App) WaitReady(ctx context.Context) error {
	for _, router := range a.routers {
		select {
		case <-router.Running():
		case <-ctx.Done():
			return ctx.Err()
		case err := <-a.errCh:
			return err
		}
	}
	for _, daemon := range a.daemons {
		if err := daemon.WaitReady(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Close cancels background loops, closes the router, waits for workers, and releases the pool.
func (a *App) Close() error {
	a.cancel()
	var firstErr error
	for _, router := range a.routers {
		if err := router.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	a.wg.Wait()
	a.pool.Close()
	return firstErr
}

func (a *App) report(err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	select {
	case a.errCh <- err:
	default:
	}
}

func consumerDaemonOptions(schema string) []consumer.Option {
	prefix := schema + "."
	return []consumer.Option{
		consumer.WithInstancesTable(prefix + "consumer_instances"),
		consumer.WithAssignmentsTable(prefix + "consumer_assignments"),
		consumer.WithCheckpointsTable(prefix + "consumer_checkpoints"),
		consumer.WithLeaderLeasesTable(prefix + "consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(25 * time.Millisecond),
		consumer.WithMaxPollInterval(100 * time.Millisecond),
		consumer.WithDispatcherInterval(25 * time.Millisecond),
		consumer.WithRebalanceInterval(50 * time.Millisecond),
		consumer.WithHeartbeatInterval(500 * time.Millisecond),
		consumer.WithHeartbeatTimeout(5 * time.Second),
		consumer.WithBatchPause(10 * time.Millisecond),
		consumer.WithShutdownTimeout(2 * time.Second),
	}
}
