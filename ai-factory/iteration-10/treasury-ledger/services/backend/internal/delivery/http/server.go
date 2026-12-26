package httpdelivery

import (
	"context"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http/openapi"
)

type Handler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
}

func NewHandler(cmdBus *command.Bus, queryBus *query.Bus) *Handler {
	return &Handler{
		cmdBus:   cmdBus,
		queryBus: queryBus,
	}
}

func NewHTTPHandler(
	cmdBus *command.Bus,
	queryBus *query.Bus,
	sec *SecurityHandler,
	webhookSecret []byte,
	readyCheck func(ctx context.Context) error,
) (http.Handler, error) {
	h := NewHandler(cmdBus, queryBus)
	oasServer, err := openapi.NewServer(
		h,
		sec,
		openapi.WithNotFound(func(rw http.ResponseWriter, _ *http.Request) {
			writeJSON(rw, http.StatusNotFound, errorResponse("not_found", "resource not found"))
		}),
		openapi.WithMethodNotAllowed(func(rw http.ResponseWriter, _ *http.Request, _ string) {
			writeJSON(rw, http.StatusMethodNotAllowed, errorResponse("method_not_allowed", "method not allowed"))
		}),
	)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(rw http.ResponseWriter, _ *http.Request) {
		writeJSON(rw, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/readyz", func(rw http.ResponseWriter, r *http.Request) {
		if readyCheck != nil {
			if err := readyCheck(r.Context()); err != nil {
				writeJSON(rw, http.StatusServiceUnavailable, errorResponse("not_ready", "dependencies unavailable"))
				return
			}
		}
		writeJSON(rw, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.Handle("/webhooks/payment-provider", NewWebhookHandler(cmdBus, webhookSecret))
	mux.Handle("/", oasServer)
	return mux, nil
}
