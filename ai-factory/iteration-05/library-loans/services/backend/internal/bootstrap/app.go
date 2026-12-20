package bootstrap

import (
	"context"
	"errors"
	"net/http"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	lendingcqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/cqrs"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/messaging"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/projections"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/subscribers"
	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
	httpdelivery "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/delivery/http"
)

// Config configures the lending application composition root.
type Config struct {
	DSN                    string
	Pool                   *pgxpool.Pool
	Logger                 watermill.LoggerAdapter
	MaxConns               int32
	Broker                 messaging.Broker
	CommandMiddlewares     []command.Middleware
	RouterMiddlewares      []message.HandlerMiddleware
	WrapEventSink          func(persistence.EventSink) persistence.EventSink
	WrapProjection         func(persistence.ProjectionWriter) persistence.ProjectionWriter
	WrapForwarderPublisher func(message.Publisher) message.Publisher
}

// App owns the lending buses, background workers, broker, and database pool.
type App struct {
	pool             *pgxpool.Pool
	ownsPool         bool
	broker           messaging.Broker
	ownsBroker       bool
	commandBus       *command.Bus
	queryBus         *query.Bus
	server           *httpdelivery.Server
	router           *message.Router
	forwarder        *forwarder.Forwarder
	routerCancel     context.CancelFunc
	forwarderCancel  context.CancelFunc
	routerStarted    bool
	forwarderStarted bool
}

// NewApp wires the lending bounded context and returns a startable application.
func NewApp(ctx context.Context, cfg Config) (*App, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = watermill.NopLogger{}
	}

	pool := cfg.Pool
	ownsPool := false
	if pool == nil {
		opened, err := OpenPool(ctx, cfg.DSN, cfg.MaxConns)
		if err != nil {
			return nil, err
		}
		pool = opened
		ownsPool = true
	}

	broker := cfg.Broker
	ownsBroker := false
	if broker == nil {
		broker = gochannel.NewGoChannel(gochannel.Config{OutputChannelBuffer: 1024}, logger)
		ownsBroker = true
	}

	var projection persistence.ProjectionWriter = projections.NewCatalogProjection()
	if cfg.WrapProjection != nil {
		projection = cfg.WrapProjection(projection)
	}
	var sink persistence.EventSink = messaging.NewOutboxPublisher(logger)
	if cfg.WrapEventSink != nil {
		sink = cfg.WrapEventSink(sink)
	}

	executor := persistence.NewExecutor(pool, projection, sink)
	commandBus, err := newCommandBus(cfg.CommandMiddlewares)
	if err != nil {
		closeOwned(broker, ownsBroker, pool, ownsPool)
		return nil, err
	}
	queryBus, err := newQueryBus()
	if err != nil {
		closeOwned(broker, ownsBroker, pool, ownsPool)
		return nil, err
	}

	command.MustRegister(commandBus, lendingcqrs.NewCatalogCopyHandler(executor))
	command.MustRegister(commandBus, lendingcqrs.NewCheckoutCopyHandler(executor))
	command.MustRegister(commandBus, lendingcqrs.NewReturnCopyHandler(executor))
	command.MustRegister(commandBus, lendingcqrs.NewClearDamagedCopyHandler(executor))
	command.MustRegister(commandBus, lendingcqrs.NewRestockCopyHandler(executor))
	command.MustRegister(commandBus, lendingcqrs.NewQuarantineDamagedCopyHandler(executor))

	reader := projections.NewCatalogReader(pool)
	query.MustRegister(queryBus, lendingcqrs.NewGetCopyHandler(reader))
	query.MustRegister(queryBus, lendingcqrs.NewListCopiesHandler(reader))

	returnDisposition := subscribers.NewReturnDisposition(commandBus)
	router, err := messaging.NewRouter(
		broker,
		logger,
		"lending_return_disposition",
		publiceventsv1.TopicLoanReturnedV1,
		returnDisposition.Handle,
		cfg.RouterMiddlewares...,
	)
	if err != nil {
		closeOwned(broker, ownsBroker, pool, ownsPool)
		return nil, err
	}

	var targetPublisher message.Publisher = broker
	if cfg.WrapForwarderPublisher != nil {
		targetPublisher = cfg.WrapForwarderPublisher(targetPublisher)
	}
	outboxForwarder, err := messaging.NewOutboxForwarder(pool, targetPublisher, logger)
	if err != nil {
		closeOwned(broker, ownsBroker, pool, ownsPool)
		return nil, err
	}

	return &App{
		pool:       pool,
		ownsPool:   ownsPool,
		broker:     broker,
		ownsBroker: ownsBroker,
		commandBus: commandBus,
		queryBus:   queryBus,
		server:     httpdelivery.NewServer(commandBus, queryBus),
		router:     router,
		forwarder:  outboxForwarder,
	}, nil
}

// Start launches the policy router and outbox forwarder and waits until subscribed.
func (a *App) Start(ctx context.Context) error {
	if err := a.StartRouter(ctx); err != nil {
		return err
	}
	if err := a.StartForwarder(ctx); err != nil {
		a.stopRouter()
		return err
	}
	return nil
}

// StartRouter launches the policy router and waits until its handlers are subscribed.
func (a *App) StartRouter(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	routerErr := make(chan error, 1)
	go func() {
		routerErr <- a.router.Run(runCtx)
	}()
	select {
	case <-a.router.Running():
		a.routerCancel = cancel
		a.routerStarted = true
		return nil
	case err := <-routerErr:
		cancel()
		return err
	case <-runCtx.Done():
		cancel()
		return runCtx.Err()
	}
}

// StartForwarder launches the transactional outbox forwarder and waits until it is running.
func (a *App) StartForwarder(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	forwarderErr := make(chan error, 1)
	go func() {
		forwarderErr <- a.forwarder.Run(runCtx)
	}()
	select {
	case <-a.forwarder.Running():
		a.forwarderCancel = cancel
		a.forwarderStarted = true
		return nil
	case err := <-forwarderErr:
		cancel()
		return err
	case <-runCtx.Done():
		cancel()
		return runCtx.Err()
	}
}

// Handler returns the HTTP delivery handler.
func (a *App) Handler() http.Handler {
	return a.server.Handler()
}

// Pool returns the application's pgx pool.
func (a *App) Pool() *pgxpool.Pool {
	return a.pool
}

// Broker returns the configured Watermill broker.
func (a *App) Broker() messaging.Broker {
	return a.broker
}

// Close stops background workers and releases owned resources.
func (a *App) Close() error {
	var errs []error
	if a.forwarderStarted {
		if a.forwarderCancel != nil {
			a.forwarderCancel()
		}
		if err := a.forwarder.Close(); err != nil {
			errs = append(errs, err)
		}
		a.forwarderStarted = false
	}
	if a.routerStarted {
		if a.routerCancel != nil {
			a.routerCancel()
		}
		if err := a.router.Close(); err != nil {
			errs = append(errs, err)
		}
		a.routerStarted = false
	}
	if a.ownsBroker && a.broker != nil {
		if err := a.broker.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if a.ownsPool && a.pool != nil {
		a.pool.Close()
	}
	return errors.Join(errs...)
}

func (a *App) stopRouter() {
	if !a.routerStarted {
		return
	}
	if a.routerCancel != nil {
		a.routerCancel()
	}
	_ = a.router.Close()
	a.routerStarted = false
}

func closeOwned(broker messaging.Broker, ownsBroker bool, pool *pgxpool.Pool, ownsPool bool) {
	if ownsBroker && broker != nil {
		_ = broker.Close()
	}
	if ownsPool && pool != nil {
		pool.Close()
	}
}
