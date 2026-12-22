package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/kek"

	lendingmessaging "example.com/library-loans/services/backend/internal/component/lending/infra/messaging"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
)

// Options provides generic instrumentation and extension slots without test-specific types.
type Options struct {
	Clock                 func() time.Time
	Logger                watermill.LoggerAdapter
	CommandMiddlewares    []command.Middleware
	ConsumerMiddlewares   []message.HandlerMiddleware
	CopyEffects           []persistence.CopyEventEffect
	LateFeeEffects        []persistence.LateFeeEventEffect
	OutboxWriterDecorator func(persistence.OutboxWriter) persistence.OutboxWriter
}

func mergeOptions(opts []Options) Options {
	var merged Options
	for _, opt := range opts {
		if opt.Clock != nil {
			merged.Clock = opt.Clock
		}
		if opt.Logger != nil {
			merged.Logger = opt.Logger
		}
		merged.CommandMiddlewares = append(merged.CommandMiddlewares, opt.CommandMiddlewares...)
		merged.ConsumerMiddlewares = append(merged.ConsumerMiddlewares, opt.ConsumerMiddlewares...)
		merged.CopyEffects = append(merged.CopyEffects, opt.CopyEffects...)
		merged.LateFeeEffects = append(merged.LateFeeEffects, opt.LateFeeEffects...)
		if opt.OutboxWriterDecorator != nil {
			merged.OutboxWriterDecorator = opt.OutboxWriterDecorator
		}
	}
	return merged
}

// App wires persistence, buses, crypto, outbox forwarder, and the inbound router.
type App struct {
	Config     Config
	Pool       *pgxpool.Pool
	Broker     *gochannel.GoChannel
	CommandBus *command.Bus
	QueryBus   *query.Bus
	Router     *message.Router
	Forwarder  *forwarder.Forwarder
	Crypto     *persistence.OutboxCrypto

	cachingKeyring *kek.CachingKeyring
	logger         watermill.LoggerAdapter

	startMu   sync.Mutex
	started   bool
	runCancel context.CancelFunc
	wg        sync.WaitGroup

	closeOnce sync.Once
	closeErr  error
}

// NewApp constructs the wired application and applies database migrations.
func NewApp(ctx context.Context, cfg Config, opts ...Options) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	merged := mergeOptions(opts)
	clock := merged.Clock
	if clock == nil {
		clock = time.Now
	}
	logger := merged.Logger
	if logger == nil {
		logger = watermill.NopLogger{}
	}

	pool, err := newPool(ctx, cfg)
	if err != nil {
		return nil, err
	}
	cleanup := []func(){func() { pool.Close() }}
	success := false
	defer func() {
		if success {
			return
		}
		for i := len(cleanup) - 1; i >= 0; i-- {
			cleanup[i]()
		}
	}()

	cachingKeyring, crypto, err := newCrypto(cfg, pool)
	if err != nil {
		return nil, err
	}
	cleanup = append(cleanup, func() { cachingKeyring.Close() })

	broker := newBroker(logger)
	cleanup = append(cleanup, func() { _ = broker.Close() })

	schema := lendingmessaging.NewOutboxSchemaAdapter()
	outboxWriter := newOutboxWriter(logger, schema, cfg.ForwarderTopic, merged.OutboxWriterDecorator)
	copyWriter := persistence.NewCopyWriter(pool, newCopyEffects(outboxWriter, crypto, merged)...)
	lateFeeWriter := persistence.NewLateFeeWriter(pool, newLateFeeEffects(merged)...)

	commandBus, err := newCommandBus(merged.CommandMiddlewares...)
	if err != nil {
		return nil, fmt.Errorf("create command bus: %w", err)
	}
	if err := registerCommandHandlers(commandBus, copyWriter, lateFeeWriter); err != nil {
		return nil, fmt.Errorf("register command handlers: %w", err)
	}
	queryBus, err := newQueryBus()
	if err != nil {
		return nil, fmt.Errorf("create query bus: %w", err)
	}
	if err := registerQueryHandlers(queryBus, pool); err != nil {
		return nil, fmt.Errorf("register query handlers: %w", err)
	}

	merged.Clock = clock
	router, err := newConsumerRouter(cfg, merged, logger, broker, crypto, commandBus)
	if err != nil {
		return nil, fmt.Errorf("create consumer router: %w", err)
	}
	forwarderInstance, err := newOutboxForwarder(cfg, pool, broker, logger, schema)
	if err != nil {
		return nil, fmt.Errorf("create outbox forwarder: %w", err)
	}

	success = true
	return &App{
		Config:         cfg,
		Pool:           pool,
		Broker:         broker,
		CommandBus:     commandBus,
		QueryBus:       queryBus,
		Router:         router,
		Forwarder:      forwarderInstance,
		Crypto:         crypto,
		cachingKeyring: cachingKeyring,
		logger:         logger,
	}, nil
}

// Start launches the outbox forwarder and consumer router, returning once both are running.
func (a *App) Start(ctx context.Context) error {
	a.startMu.Lock()
	if a.started {
		a.startMu.Unlock()
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	a.runCancel = cancel
	a.started = true
	a.startMu.Unlock()

	errCh := make(chan error, 2)
	a.wg.Add(2)
	go func() {
		defer a.wg.Done()
		if err := a.Forwarder.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
			select {
			case errCh <- fmt.Errorf("run outbox forwarder: %w", err):
			default:
				a.logger.Error("outbox forwarder stopped", err, nil)
			}
		}
	}()
	go func() {
		defer a.wg.Done()
		if err := a.Router.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
			select {
			case errCh <- fmt.Errorf("run router: %w", err):
			default:
				a.logger.Error("router stopped", err, nil)
			}
		}
	}()

	forwarderRunning := a.Forwarder.Running()
	routerRunning := a.Router.Running()
	for forwarderRunning != nil || routerRunning != nil {
		select {
		case <-forwarderRunning:
			forwarderRunning = nil
		case <-routerRunning:
			routerRunning = nil
		case err := <-errCh:
			cancel()
			return err
		case <-ctx.Done():
			cancel()
			return ctx.Err()
		}
	}
	return nil
}

// Close gracefully stops the forwarder and router, then releases broker, key cache, and pool.
func (a *App) Close() error {
	a.closeOnce.Do(func() {
		var errs []error
		a.startMu.Lock()
		started := a.started
		cancel := a.runCancel
		a.startMu.Unlock()
		if started {
			if a.Forwarder != nil {
				if err := a.Forwarder.Close(); err != nil {
					errs = append(errs, fmt.Errorf("close outbox forwarder: %w", err))
				}
			}
			if a.Router != nil {
				if err := a.Router.Close(); err != nil {
					errs = append(errs, fmt.Errorf("close router: %w", err))
				}
			}
			if cancel != nil {
				cancel()
			}
			a.wg.Wait()
		}
		if a.Broker != nil {
			if err := a.Broker.Close(); err != nil {
				errs = append(errs, fmt.Errorf("close broker: %w", err))
			}
		}
		if a.cachingKeyring != nil {
			a.cachingKeyring.Close()
		}
		if a.Pool != nil {
			a.Pool.Close()
		}
		a.closeErr = errors.Join(errs...)
	})
	return a.closeErr
}

// InvalidateKeyCache scrubs cached plaintext DEKs after erasure or test reset.
func (a *App) InvalidateKeyCache() {
	if a != nil && a.cachingKeyring != nil {
		a.cachingKeyring.Invalidate()
	}
}

// DestroyPatronKeys performs crypto-shredding for one patron entity scope.
func (a *App) DestroyPatronKeys(ctx context.Context, patronID string) error {
	if a == nil || a.Crypto == nil {
		return fmt.Errorf("app is not initialized")
	}
	return a.Crypto.DestroyEntityKeys(ctx, persistence.EntityScopePatron, patronID)
}
