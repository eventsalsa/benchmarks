package httpapi

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

// Handler implements the generated ogen HTTP server interface.
type Handler struct {
	commands *command.Bus
	queries  *query.Bus
	clock    func() time.Time
}

// NewHandler creates REST handlers backed by the wired CQRS buses.
func NewHandler(commands *command.Bus, queries *query.Bus, clock func() time.Time) *Handler {
	if clock == nil {
		clock = time.Now
	}
	return &Handler{commands: commands, queries: queries, clock: clock}
}
