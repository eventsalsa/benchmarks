package bootstrap

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/shared"
)

const defaultBankHTTPTimeout = 10 * time.Second

type appOptions struct {
	router           *message.Router
	pubsub           PubSub
	bankHTTPClient   *http.Client
	consumerObserver consumer.Observer
}

// Option configures App construction without test-only hooks in production packages.
type Option func(*appOptions)

// WithRouter injects a Watermill router instead of constructing a default one.
func WithRouter(router *message.Router) Option {
	return func(o *appOptions) {
		o.router = router
	}
}

// WithPubSub injects the broker pub/sub implementation.
func WithPubSub(pubsub PubSub) Option {
	return func(o *appOptions) {
		o.pubsub = pubsub
	}
}

// WithBankHTTPClient injects the HTTP client used by the bank payout gateway.
func WithBankHTTPClient(client *http.Client) Option {
	return func(o *appOptions) {
		o.bankHTTPClient = client
	}
}

// WithConsumerObserver injects the consumer telemetry observer.
func WithConsumerObserver(observer consumer.Observer) Option {
	return func(o *appOptions) {
		o.consumerObserver = observer
	}
}

// App holds the fully wired treasury-ledger runtime dependencies.
type App struct {
	Config         Config
	Pool           *pgxpool.Pool
	PubSub         PubSub
	CommandBus     *command.Bus
	QueryBus       *query.Bus
	Router         *message.Router
	Forwarder      *forwarder.Forwarder
	ExpensesDaemon *consumer.Daemon
	PayoutsDaemon  *consumer.Daemon
	closers        []io.Closer
}

// NewApp opens PostgreSQL, applies migrations, and wires both bounded contexts and messaging.
func NewApp(ctx context.Context, cfg Config, opts ...Option) (*App, error) {
	options := appOptions{
		bankHTTPClient:   &http.Client{Timeout: defaultBankHTTPTimeout},
		consumerObserver: consumer.NoopObserver{},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	slogLogger := slog.Default()
	watermillLogger := watermill.NewSlogLogger(slogLogger)
	storeLogger := shared.NewStoreLogger(slogLogger)

	pool, err := OpenDatabase(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := RunMigrations(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}

	cmdBus, err := NewCommandBus()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("command bus: %w", err)
	}
	queryBus, err := NewQueryBus()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("query bus: %w", err)
	}

	pubsub := options.pubsub
	var ownedPubSub io.Closer
	if pubsub == nil {
		defaultPubSub := newDefaultPubSub(watermillLogger)
		pubsub = defaultPubSub
		ownedPubSub = defaultPubSub
	}

	app := &App{
		Config:     cfg,
		Pool:       pool,
		PubSub:     pubsub,
		CommandBus: cmdBus,
		QueryBus:   queryBus,
	}
	if ownedPubSub != nil {
		app.closers = append(app.closers, ownedPubSub)
	}

	var brokerPublisher message.Publisher = pubsub
	expensesMod, err := setupExpensesModule(pool, brokerPublisher, cmdBus, queryBus, storeLogger, options.consumerObserver)
	if err != nil {
		app.Close()
		return nil, err
	}
	payoutsMod, err := setupPayoutsModule(
		pool,
		cfg.BankBaseURL,
		options.bankHTTPClient,
		watermillLogger,
		cmdBus,
		queryBus,
		storeLogger,
		options.consumerObserver,
	)
	if err != nil {
		app.Close()
		return nil, err
	}

	router, outboxForwarder, err := setupMessaging(pool, pubsub, options.router, cmdBus, watermillLogger)
	if err != nil {
		app.Close()
		return nil, err
	}

	app.ExpensesDaemon = expensesMod.daemon
	app.PayoutsDaemon = payoutsMod.daemon
	app.Router = router
	app.Forwarder = outboxForwarder
	return app, nil
}

// Close releases resources owned by the application.
func (a *App) Close() {
	for i := len(a.closers) - 1; i >= 0; i-- {
		_ = a.closers[i].Close()
	}
	a.closers = nil
	a.Pool.Close()
}
