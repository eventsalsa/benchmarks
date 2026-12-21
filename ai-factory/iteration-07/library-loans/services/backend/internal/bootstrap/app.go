// Package bootstrap wires the lending bounded context into runnable buses,
// messaging workers, and the HTTP delivery handler.
package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	messaging "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	persistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	deliveryhttp "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

// Config holds composition-root settings and legitimate wiring hooks.
type Config struct {
	DatabaseURL          string
	HMACSecret           []byte
	Clock                func() time.Time
	Logger               watermill.LoggerAdapter
	CommandMiddlewares   []command.Middleware
	OutboxDecorator      func(persistence.OutboxWriter) persistence.OutboxWriter
	SubscriberMiddleware func(name string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc
}

// App exposes the wired lending runtime pieces.
type App struct {
	Pool       *pgxpool.Pool
	CommandBus *command.Bus
	QueryBus   *query.Bus
	Broker     *gochannel.GoChannel
	Router     *message.Router
	Forwarder  *forwarder.Forwarder
	Handler    http.Handler
}

// New wires the pool, buses, messaging workers, and HTTP handler.
func New(ctx context.Context, cfg Config) (*App, error) {
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	logger := cfg.Logger
	if logger == nil {
		logger = watermill.NewStdLogger(false, false)
	}

	pool, err := NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	var outbox persistence.OutboxWriter = messaging.NewOutboxWriter(logger)
	if cfg.OutboxDecorator != nil {
		outbox = cfg.OutboxDecorator(outbox)
	}

	commandBus, err := newCommandBus(cfg.CommandMiddlewares, pool, outbox)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("wire command bus: %w", err)
	}

	queryBus, err := newQueryBus(pool)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("wire query bus: %w", err)
	}

	wiring, err := newMessaging(pool, commandBus, clock, logger, cfg.SubscriberMiddleware)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("wire messaging: %w", err)
	}

	handler := deliveryhttp.NewHandler(commandBus, queryBus, cfg.HMACSecret, clock)

	return &App{
		Pool:       pool,
		CommandBus: commandBus,
		QueryBus:   queryBus,
		Broker:     wiring.broker,
		Router:     wiring.router,
		Forwarder:  wiring.forwarder,
		Handler:    handler,
	}, nil
}

// Close shuts down messaging workers and releases the PostgreSQL pool.
func (a *App) Close() error {
	routerErr := a.Router.Close()
	a.Pool.Close()
	return routerErr
}
