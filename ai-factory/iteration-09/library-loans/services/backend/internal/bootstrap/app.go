package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	lendingcqrs "example.com/library-lending/backend/internal/component/lending/infra/cqrs"
	"example.com/library-lending/backend/internal/component/lending/infra/messaging"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"example.com/library-lending/backend/internal/component/lending/infra/reactors"
	"example.com/library-lending/backend/internal/component/lending/infra/subscribers"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Options allows composition-time decoration of buses, policies, and outbox ports.
type Options struct {
	Logger             watermill.LoggerAdapter
	CommandMiddlewares []command.Middleware
	PolicyWrapper      messaging.PolicyHandlerWrapper
	OutboxDecorator    func(persistence.EventOutbox) persistence.EventOutbox
	// PoolMaxConns overrides the default server pool budget when non-zero; integration tests pin 8.
	PoolMaxConns int32
}

// App owns the shared pool, CQRS buses, broker, forwarder, and policy router.
type App struct {
	pool       *pgxpool.Pool
	crypto     *persistence.CryptoSuite
	broker     *gochannel.GoChannel
	commandBus *command.Bus
	queryBus   *query.Bus
	forwarder  *messaging.Forwarder
	router     *message.Router
	logger     watermill.LoggerAdapter

	mu               sync.Mutex
	started          bool
	routerStarted    bool
	forwarderStarted bool
	cancel           context.CancelFunc
	wg               sync.WaitGroup
	errCh            chan error
	closeOnce        sync.Once
}

// New wires the full lending application, applies migrations, and prepares workers.
func New(ctx context.Context, cfg Config, opts ...Options) (*App, error) {
	var options Options
	if len(opts) > 0 {
		options = opts[0]
	}
	logger := options.Logger
	if logger == nil {
		logger = watermill.NewStdLogger(false, false)
	}
	maxConns := options.PoolMaxConns
	if maxConns == 0 {
		maxConns = defaultPoolMaxConns
	}
	pool, err := NewPoolWithMaxConns(ctx, cfg.DatabaseURL, maxConns)
	if err != nil {
		return nil, err
	}
	if err := RunMigrations(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	crypto, err := persistence.NewCryptoSuite(cfg.KEK, cfg.BlindIndexKey)
	if err != nil {
		pool.Close()
		return nil, err
	}
	store := persistence.NewQueryStore(pool, crypto)
	broker := gochannel.NewGoChannel(gochannel.Config{
		BlockPublishUntilSubscriberAck: false,
	}, logger)
	var outbox persistence.EventOutbox = messaging.NewOutbox(logger, reactors.NewEncoder())
	if options.OutboxDecorator != nil {
		outbox = options.OutboxDecorator(outbox)
	}
	deps := lendingcqrs.Dependencies{
		Pool:   pool,
		Crypto: crypto,
		Outbox: outbox,
		Store:  store,
	}
	commandBus, err := newCommandBus(deps, options.CommandMiddlewares)
	if err != nil {
		_ = broker.Close()
		pool.Close()
		return nil, err
	}
	queryBus, err := newQueryBus(deps)
	if err != nil {
		_ = broker.Close()
		pool.Close()
		return nil, err
	}
	forwarder, err := messaging.NewForwarder(pool, broker, logger)
	if err != nil {
		_ = broker.Close()
		pool.Close()
		return nil, err
	}
	policyHandlers := subscribers.Handlers{
		CheckoutCopyPolicy:     subscribers.NewCheckoutCopyPolicyHandler(commandBus).Handle,
		CopyDispositionPolicy:  subscribers.NewCopyDispositionPolicyHandler(commandBus).Handle,
		LateFeePolicy:          subscribers.NewLateFeePolicyHandler(commandBus).Handle,
		ReturnAuditPolicy:      subscribers.NewReturnAuditPolicyHandler(commandBus).Handle,
		PatronSuspensionPolicy: subscribers.NewPatronSuspensionPolicyHandler(commandBus).Handle,
	}
	router, err := messaging.NewPolicyRouter(logger, broker, policyHandlers, options.PolicyWrapper)
	if err != nil {
		_ = forwarder.Close()
		_ = broker.Close()
		pool.Close()
		return nil, err
	}
	return &App{
		pool:       pool,
		crypto:     crypto,
		broker:     broker,
		commandBus: commandBus,
		queryBus:   queryBus,
		forwarder:  forwarder,
		router:     router,
		logger:     logger,
		errCh:      make(chan error, 2),
	}, nil
}

func (a *App) Pool() *pgxpool.Pool              { return a.pool }
func (a *App) Crypto() *persistence.CryptoSuite { return a.crypto }
func (a *App) Broker() *gochannel.GoChannel     { return a.broker }
func (a *App) CommandBus() *command.Bus         { return a.commandBus }
func (a *App) QueryBus() *query.Bus             { return a.queryBus }
func (a *App) Logger() watermill.LoggerAdapter  { return a.logger }

// StartWorkers starts the policy router and then the outbox forwarder.
func (a *App) StartWorkers(ctx context.Context) error {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return nil
	}
	a.started = true
	workerCtx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.mu.Unlock()

	if err := a.startRouter(workerCtx); err != nil {
		cancel()
		return err
	}
	a.mu.Lock()
	a.routerStarted = true
	a.mu.Unlock()
	if err := a.startForwarder(workerCtx); err != nil {
		_ = a.router.Close()
		cancel()
		return err
	}
	a.mu.Lock()
	a.forwarderStarted = true
	a.mu.Unlock()
	_ = ctx
	return nil
}

func (a *App) startRouter(ctx context.Context) error {
	started := make(chan struct{})
	runErr := make(chan error, 1)
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		go func() {
			select {
			case <-a.router.Running():
				close(started)
			case <-ctx.Done():
			}
		}()
		if err := a.router.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			wrapped := fmt.Errorf("policy router: %w", err)
			a.reportError(wrapped)
			runErr <- wrapped
		}
	}()
	select {
	case <-started:
		return nil
	case err := <-runErr:
		return err
	case <-time.After(5 * time.Second):
		return fmt.Errorf("policy router did not start")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *App) startForwarder(ctx context.Context) error {
	started := make(chan struct{})
	runErr := make(chan error, 1)
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		go func() {
			select {
			case <-a.forwarder.Running():
				close(started)
			case <-ctx.Done():
			}
		}()
		if err := a.forwarder.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			wrapped := fmt.Errorf("outbox forwarder: %w", err)
			a.reportError(wrapped)
			runErr <- wrapped
		}
	}()
	select {
	case <-started:
		return nil
	case err := <-runErr:
		return err
	case <-time.After(5 * time.Second):
		return fmt.Errorf("outbox forwarder did not start")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *App) reportError(err error) {
	select {
	case a.errCh <- err:
	default:
	}
}

// Errors returns asynchronous worker failures.
func (a *App) Errors() <-chan error {
	return a.errCh
}

// Shutdown stops the policy router and then the outbox forwarder.
func (a *App) Shutdown(ctx context.Context) error {
	a.mu.Lock()
	cancel := a.cancel
	started := a.started
	routerStarted := a.routerStarted
	forwarderStarted := a.forwarderStarted
	a.mu.Unlock()
	if !started {
		return nil
	}

	var firstErr error
	if routerStarted {
		if err := a.router.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if forwarderStarted {
		if err := a.forwarder.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		a.wg.Wait()
		close(done)
	}()
	if started {
		select {
		case <-done:
		case <-ctx.Done():
			if firstErr == nil {
				firstErr = ctx.Err()
			}
		}
	}
	return firstErr
}

// Close releases the PostgreSQL pool and broker.
func (a *App) Close() {
	a.closeOnce.Do(func() {
		if a.broker != nil {
			_ = a.broker.Close()
		}
		if a.pool != nil {
			a.pool.Close()
		}
	})
}
