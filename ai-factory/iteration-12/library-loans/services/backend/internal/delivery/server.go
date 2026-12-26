package delivery

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

type Handler struct {
	cmdBus *command.Bus
	qryBus *query.Bus
}

func NewHandler(cmdBus *command.Bus, qryBus *query.Bus) *Handler {
	return &Handler{
		cmdBus: cmdBus,
		qryBus: qryBus,
	}
}

func (h *Handler) GetHealth(_ context.Context) (*oas.HealthResponse, error) {
	return &oas.HealthResponse{Status: "ok"}, nil
}
