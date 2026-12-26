package httpapi

import (
	"context"
	"log/slog"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/delivery/http/oas"
)

// Handler implements oas.Handler by delegating directly to wired CQRS buses.
type Handler struct {
	cmdBus *command.Bus
	qryBus *query.Bus
	logger *slog.Logger
}

// NewHandler constructs a thin HTTP Handler over command and query buses.
func NewHandler(cmdBus *command.Bus, qryBus *query.Bus, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		cmdBus: cmdBus,
		qryBus: qryBus,
		logger: logger,
	}
}

// Healthz implements the public GET /healthz endpoint.
func (h *Handler) Healthz(_ context.Context) (*oas.HealthResponse, error) {
	return &oas.HealthResponse{Status: "ok"}, nil
}

// NewServer builds the mounted ogen *oas.Server with fail-closed auth and non-disclosing errors.
func NewServer(cmdBus *command.Bus, qryBus *query.Bus, tokens AuthTokens, logger *slog.Logger) (*oas.Server, error) {
	h := NewHandler(cmdBus, qryBus, logger)
	sec := NewSecurityHandler(tokens)
	return oas.NewServer(h, sec, oas.WithErrorHandler(HTTPErrorHandler(logger)))
}
