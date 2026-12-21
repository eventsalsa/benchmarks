// Package bootstrap is the composition root wiring persistence, buses, messaging, and consumers.
package bootstrap

import (
	"net/http"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

// Config configures the runnable application wiring.
type Config struct {
	Pool              *pgxpool.Pool
	HTTPClient        *http.Client
	DatabaseURL       string
	BankPayoutBaseURL string
	SkipMigrations    bool
	DisableBackground bool
	Hooks             Hooks
}

// Hooks provides optional integration-test decorators without importing tracing libraries here.
type Hooks struct {
	CommandMiddleware            command.Middleware
	WrapExpensesEventStore       func(store.EventStore) store.EventStore
	WrapPayoutsEventStore        func(store.EventStore) store.EventStore
	WrapExpensesInlineProjection func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapPayoutsTxProjection      func(consumer.TxProjection) consumer.TxProjection
	WrapExpensesRelay            func(consumer.Reactor) consumer.Reactor
	WrapPayoutsBankPolicy        func(consumer.Reactor) consumer.Reactor
	WrapHTTPClient               func(*http.Client) *http.Client
	WrapPublisher                func(message.Publisher) message.Publisher
	WrapInboundHandler           func(message.NoPublishHandlerFunc) message.NoPublishHandlerFunc
	OnBroker                     func(message.Publisher, message.Subscriber)
}
