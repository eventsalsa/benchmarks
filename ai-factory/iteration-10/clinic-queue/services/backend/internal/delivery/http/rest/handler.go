package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

// Handler implements gen.Handler delegating strictly to command.Bus and query.Bus.
type Handler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
}

func NewHandler(cmdBus *command.Bus, queryBus *query.Bus) *Handler {
	return &Handler{cmdBus: cmdBus, queryBus: queryBus}
}

func (h *Handler) HealthCheck(_ context.Context) (*gen.HealthResponse, error) {
	return &gen.HealthResponse{Status: "ok"}, nil
}

func (h *Handler) NewError(_ context.Context, err error) *gen.ErrorResponseStatusCode {
	return mapError(err)
}

func optNilDateTime(t *time.Time) gen.OptNilDateTime {
	if t == nil {
		return gen.OptNilDateTime{}
	}
	return gen.NewOptNilDateTime(*t)
}
