package deliveryhttp

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

// Deps carries the buses and secrets needed by the HTTP delivery layer.
type Deps struct {
	ExpensesCommands  *command.Bus
	ExpensesQueries   *query.Bus
	PayoutsCommands   *command.Bus
	PayoutsQueries    *query.Bus
	BankWebhookSecret []byte
}

type routerConfig struct {
	handlerWrapper        func(http.Handler) http.Handler
	webhookHandlerWrapper func(http.Handler) http.Handler
}

// RouterOption configures HTTP middleware hooks.
type RouterOption func(*routerConfig)

// WithHandlerWrapper wraps the whole ServeMux with middleware.
func WithHandlerWrapper(fn func(http.Handler) http.Handler) RouterOption {
	return func(cfg *routerConfig) {
		cfg.handlerWrapper = fn
	}
}

// WithWebhookHandlerWrapper wraps only the bank webhook handler.
func WithWebhookHandlerWrapper(fn func(http.Handler) http.Handler) RouterOption {
	return func(cfg *routerConfig) {
		cfg.webhookHandlerWrapper = fn
	}
}

// NewRouter wires all REST and webhook routes onto an http.ServeMux.
func NewRouter(deps Deps, opts ...RouterOption) http.Handler {
	cfg := routerConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	expenses := NewExpensesHandlers(deps.ExpensesCommands, deps.ExpensesQueries)
	payouts := NewPayoutsHandlers(deps.PayoutsCommands, deps.PayoutsQueries)
	webhook := NewBankWebhookHandler(deps.PayoutsCommands, deps.BankWebhookSecret)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /expenses", expenses.Submit)
	mux.HandleFunc("POST /expenses/{id}/receipts", expenses.AttachReceipt)
	mux.HandleFunc("POST /expenses/{id}/approve", expenses.Approve)
	mux.HandleFunc("POST /expenses/{id}/reject", expenses.Reject)
	mux.HandleFunc("GET /expenses", expenses.List)
	mux.HandleFunc("GET /expenses/{id}", expenses.Get)

	mux.HandleFunc("POST /payouts/{id}/retry", payouts.Retry)
	mux.HandleFunc("GET /payouts", payouts.List)
	mux.HandleFunc("GET /payouts/{id}", payouts.Get)

	var webhookHandler http.Handler = http.HandlerFunc(webhook.Handle)
	if cfg.webhookHandlerWrapper != nil {
		webhookHandler = cfg.webhookHandlerWrapper(webhookHandler)
	}
	mux.Handle("POST /webhooks/bank", webhookHandler)

	if cfg.handlerWrapper != nil {
		return cfg.handlerWrapper(mux)
	}
	return mux
}
