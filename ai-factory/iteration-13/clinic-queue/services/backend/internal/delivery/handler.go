package delivery

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
)

// APIHandler implements the generated openapi.Handler strictly via CQRS buses.
type APIHandler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
}

var _ openapi.Handler = (*APIHandler)(nil)

// NewAPIHandler constructs APIHandler with wired command and query buses.
func NewAPIHandler(cmdBus *command.Bus, queryBus *query.Bus) *APIHandler {
	return &APIHandler{cmdBus: cmdBus, queryBus: queryBus}
}
