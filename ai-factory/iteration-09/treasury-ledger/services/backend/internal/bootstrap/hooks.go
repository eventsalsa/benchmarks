package bootstrap

import (
	"net/http"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"

	compliancesubscribers "example.com/treasury-ledger/internal/component/compliance/infra/subscribers"
	ledgersubscribers "example.com/treasury-ledger/internal/component/ledger/infra/subscribers"
	transferssubscribers "example.com/treasury-ledger/internal/component/transfers/infra/subscribers"
)

// Hooks exposes composition-root decorators used by integration tracing without importing
// test-only packages into production components.
type Hooks struct {
	TransferEventStore         func(store.EventStore) store.EventStore
	LedgerEventStore           func(store.EventStore) store.EventStore
	ComplianceEventStore       func(store.EventStore) store.EventStore
	TransferProjection         func(cqrspostgres.Projection) cqrspostgres.Projection
	LedgerPostingsProjection   func(cqrspostgres.Projection) cqrspostgres.Projection
	LedgerBalancesProjection   func(cqrspostgres.Projection) cqrspostgres.Projection
	ComplianceProjection       func(cqrspostgres.Projection) cqrspostgres.Projection
	CommandMiddlewares         []command.Middleware
	PaymentProviderHTTPClient  func(*http.Client) *http.Client
	CustomerNotifierHTTPClient func(*http.Client) *http.Client
	ProviderSubmissionReactor  func(consumer.Reactor) consumer.Reactor
	SettlementFanoutReactor    func(consumer.TxReactor) consumer.TxReactor
	NotificationContextHook    transferssubscribers.ContextHook
	LedgerContextHook          ledgersubscribers.ContextHook
	ComplianceContextHook      compliancesubscribers.ContextHook
	TopicPublisher             func(message.Publisher) message.Publisher
}
