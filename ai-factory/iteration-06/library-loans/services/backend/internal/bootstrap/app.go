package bootstrap

import (
	"context"
	"errors"
	"sync"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	lendingcqrs "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/cqrs"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	lendingpersistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/projections"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/subscribers"
)

type Config struct {
	DSN string
}

type appOptions struct {
	commandMiddlewares        []command.Middleware
	outboxDecorator           func(lendingpersistence.OutboxWriter) lendingpersistence.OutboxWriter
	reservationsViewDecorator func(subscribers.ReservationsViewStore) subscribers.ReservationsViewStore
	handlerWrappers           []messaging.HandlerWrapper
	dlqHandler                message.NoPublishHandlerFunc
	logger                    watermill.LoggerAdapter
}

type Option func(*appOptions)

func WithCommandMiddleware(middlewares ...command.Middleware) Option {
	return func(opts *appOptions) {
		opts.commandMiddlewares = append(opts.commandMiddlewares, middlewares...)
	}
}

func WithOutboxWriterDecorator(
	decorator func(lendingpersistence.OutboxWriter) lendingpersistence.OutboxWriter,
) Option {
	return func(opts *appOptions) {
		opts.outboxDecorator = decorator
	}
}

func WithReservationsViewStoreDecorator(
	decorator func(subscribers.ReservationsViewStore) subscribers.ReservationsViewStore,
) Option {
	return func(opts *appOptions) {
		opts.reservationsViewDecorator = decorator
	}
}

func WithHandlerWrapper(wrapper messaging.HandlerWrapper) Option {
	return func(opts *appOptions) {
		opts.handlerWrappers = append(opts.handlerWrappers, wrapper)
	}
}

func WithDLQHandler(handler message.NoPublishHandlerFunc) Option {
	return func(opts *appOptions) {
		opts.dlqHandler = handler
	}
}

func WithLogger(logger watermill.LoggerAdapter) Option {
	return func(opts *appOptions) {
		opts.logger = logger
	}
}

type App struct {
	pool       *pgxpool.Pool
	commandBus *command.Bus
	queryBus   *query.Bus
	router     *message.Router
	publisher  *gochannel.GoChannel
	cancel     context.CancelFunc
	closeOnce  sync.Once
	closeErr   error
}

func New(ctx context.Context, cfg Config, opts ...Option) (*App, error) {
	options := &appOptions{logger: watermill.NopLogger{}}
	for _, opt := range opts {
		if opt != nil {
			opt(options)
		}
	}

	pool, err := NewPool(ctx, cfg.DSN)
	if err != nil {
		return nil, err
	}
	app, err := buildApp(pool, options)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return app, nil
}

func buildApp(pool *pgxpool.Pool, opts *appOptions) (*App, error) {
	var outbox lendingpersistence.OutboxWriter = messaging.NewOutboxWriter(opts.logger)
	if opts.outboxDecorator != nil {
		outbox = opts.outboxDecorator(outbox)
	}

	writeStore := lendingpersistence.NewWriteStore(pool, outbox)
	adapter := writeStore.Adapter()

	commandBus, err := NewCommandBus(opts.commandMiddlewares...)
	if err != nil {
		return nil, err
	}
	registerHandler, err := lendingcqrs.NewRegisterCopyHandler(adapter)
	if err != nil {
		return nil, err
	}
	checkoutHandler, err := lendingcqrs.NewCheckoutCopyHandler(adapter)
	if err != nil {
		return nil, err
	}
	returnHandler, err := lendingcqrs.NewReturnCopyHandler(adapter)
	if err != nil {
		return nil, err
	}
	reserveHandler, err := lendingcqrs.NewReserveCopyHandler(adapter)
	if err != nil {
		return nil, err
	}
	cancelReservationHandler, err := lendingcqrs.NewCancelReservationHandler(adapter)
	if err != nil {
		return nil, err
	}
	if err := command.Register(commandBus, registerHandler); err != nil {
		return nil, err
	}
	if err := command.Register(commandBus, checkoutHandler); err != nil {
		return nil, err
	}
	if err := command.Register(commandBus, returnHandler); err != nil {
		return nil, err
	}
	if err := command.Register(commandBus, reserveHandler); err != nil {
		return nil, err
	}
	if err := command.Register(commandBus, cancelReservationHandler); err != nil {
		return nil, err
	}

	queryBus, err := NewQueryBus()
	if err != nil {
		return nil, err
	}
	catalogReadQueries := lendingpersistence.NewCatalogReadQueries(pool)
	lateFeeReadQueries := lendingpersistence.NewLateFeeReadQueries(pool)
	reservationReadQueries := lendingpersistence.NewReservationReadQueries(pool)
	if err := query.Register(queryBus, lendingcqrs.NewListCatalogCopiesHandler(catalogReadQueries)); err != nil {
		return nil, err
	}
	if err := query.Register(queryBus, lendingcqrs.NewGetCatalogCopyHandler(catalogReadQueries)); err != nil {
		return nil, err
	}
	if err := query.Register(queryBus, lendingcqrs.NewListLateFeesHandler(lateFeeReadQueries)); err != nil {
		return nil, err
	}
	if err := query.Register(queryBus, lendingcqrs.NewGetLateFeeHandler(lateFeeReadQueries)); err != nil {
		return nil, err
	}
	if err := query.Register(queryBus, lendingcqrs.NewListReservationsHandler(reservationReadQueries)); err != nil {
		return nil, err
	}
	if err := query.Register(queryBus, lendingcqrs.NewGetReservationHandler(reservationReadQueries)); err != nil {
		return nil, err
	}

	catalogStore := projections.NewCatalogViewsStore(pool)
	lateFeesStore := projections.NewLateFeesStore(pool)
	var reservationsViewStore subscribers.ReservationsViewStore = projections.NewReservationsViewStore(pool)
	if opts.reservationsViewDecorator != nil {
		reservationsViewStore = opts.reservationsViewDecorator(reservationsViewStore)
	}
	router, publisher, err := buildRouter(opts.logger, pool, catalogStore, lateFeesStore, reservationsViewStore, opts)
	if err != nil {
		return nil, err
	}

	return &App{
		pool:       pool,
		commandBus: commandBus,
		queryBus:   queryBus,
		router:     router,
		publisher:  publisher,
	}, nil
}

func (a *App) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel
	errCh := make(chan error, 1)
	go func() {
		errCh <- a.router.Run(runCtx)
	}()

	select {
	case <-a.router.Running():
		return nil
	case err := <-errCh:
		cancel()
		return err
	case <-ctx.Done():
		cancel()
		return ctx.Err()
	}
}

func (a *App) Close() error {
	a.closeOnce.Do(func() {
		var errs []error
		if a.cancel != nil {
			a.cancel()
		}
		if err := a.router.Close(); err != nil {
			errs = append(errs, err)
		}
		if err := a.publisher.Close(); err != nil {
			errs = append(errs, err)
		}
		a.pool.Close()
		a.closeErr = errors.Join(errs...)
	})
	return a.closeErr
}

func (a *App) Pool() *pgxpool.Pool {
	return a.pool
}

func (a *App) CommandBus() *command.Bus {
	return a.commandBus
}

func (a *App) QueryBus() *query.Bus {
	return a.queryBus
}

func (a *App) Publisher() message.Publisher {
	return a.publisher
}
