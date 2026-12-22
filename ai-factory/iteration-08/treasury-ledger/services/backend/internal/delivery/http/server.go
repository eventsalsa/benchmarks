package http

import (
	"net/http"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/delivery/http/gen"
)

//go:generate go tool ogen --target gen --package gen --clean ../../../../../contracts/openapi/treasury/v1/openapi.yaml

// Handler implements the generated ogen server interface over the wired CQRS buses.
type Handler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
	now      func() time.Time
}

var _ gen.Handler = (*Handler)(nil)

// NewHandler constructs the thin HTTP delivery handler.
func NewHandler(cmdBus *command.Bus, queryBus *query.Bus) *Handler {
	return &Handler{
		cmdBus:   cmdBus,
		queryBus: queryBus,
		now:      time.Now,
	}
}

// NewServer mounts the ogen server and the raw-body HMAC webhook middleware.
func NewServer(handler *Handler, auth *BearerAuthenticator, webhookSecret string) (http.Handler, error) {
	ogenServer, err := gen.NewServer(handler, auth, gen.WithErrorHandler(HandleError))
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v1/webhooks/bank", NewWebhookSignatureMiddleware(webhookSecret)(ogenServer))
	mux.Handle("/", ogenServer)
	return mux, nil
}
