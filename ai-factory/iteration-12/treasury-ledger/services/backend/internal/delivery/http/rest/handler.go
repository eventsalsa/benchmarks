package rest

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/oapi"
)

// Handler implements oapi.Handler delegating strictly to CQRS command/query buses.
type Handler struct {
	transfersCmd *command.Bus
	transfersQry *query.Bus
	ledgerCmd    *command.Bus
	ledgerQry    *query.Bus
}

// NewHandler creates a REST Handler wired to both bounded contexts' buses.
func NewHandler(
	transfersCmd *command.Bus,
	transfersQry *query.Bus,
	ledgerCmd *command.Bus,
	ledgerQry *query.Bus,
) *Handler {
	return &Handler{
		transfersCmd: transfersCmd,
		transfersQry: transfersQry,
		ledgerCmd:    ledgerCmd,
		ledgerQry:    ledgerQry,
	}
}

// GetHealth handles GET /healthz (public liveness check).
func (h *Handler) GetHealth(_ context.Context) (*oapi.HealthResponse, error) {
	return &oapi.HealthResponse{Status: "ok"}, nil
}

// NewError maps handler errors to uniform, non-disclosing HTTP responses.
func (h *Handler) NewError(_ context.Context, err error) *oapi.ErrorResponseStatusCode {
	return mapError(err)
}
