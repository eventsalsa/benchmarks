package delivery

import (
	"context"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

// Handler implements the generated ogen gen.Handler interface using CQRS buses.
type Handler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
	readyFn  func(context.Context) error
}

var _ gen.Handler = (*Handler)(nil)

// NewHandler constructs the REST API handler.
func NewHandler(cmdBus *command.Bus, queryBus *query.Bus, readyFn func(context.Context) error) *Handler {
	return &Handler{
		cmdBus:   cmdBus,
		queryBus: queryBus,
		readyFn:  readyFn,
	}
}

// NewHTTPHandler mounts the ogen server and raw-body HMAC webhook endpoint on a single http.Handler.
func NewHTTPHandler(h *Handler, sec gen.SecurityHandler, webhook *WebhookHandler) (http.Handler, error) {
	oasServer, err := gen.NewServer(
		h,
		sec,
		gen.WithErrorHandler(NewOgenErrorHandler()),
	)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/v1/webhooks/payment-provider/settlement", webhook)
	mux.Handle("/", oasServer)
	return mux, nil
}
