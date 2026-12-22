package http

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

// Handler is the thin HTTP delivery adapter implementing the generated ogen server interface.
type Handler struct {
	commands *command.Bus
	queries  *query.Bus
	clock    func() time.Time
}

// NewHandler creates the HTTP delivery handler over wired CQRS buses.
func NewHandler(commands *command.Bus, queries *query.Bus, clock func() time.Time) *Handler {
	return &Handler{commands: commands, queries: queries, clock: clock}
}
