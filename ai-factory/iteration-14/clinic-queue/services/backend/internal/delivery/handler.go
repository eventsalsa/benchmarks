package delivery

import (
	"math"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
)

// Handler implements oas.Handler delegating strictly to wired CQRS buses.
type Handler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
}

var _ oas.Handler = (*Handler)(nil)

// NewHandler constructs a Handler over wired command and query buses.
func NewHandler(cmdBus *command.Bus, queryBus *query.Bus) *Handler {
	return &Handler{
		cmdBus:   cmdBus,
		queryBus: queryBus,
	}
}

func safeInt32(v int) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	if v < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}
