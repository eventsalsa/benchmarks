package consultation

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

type Handler struct {
	commands *command.Bus
	queries  *query.Bus
	now      func() time.Time
}

func NewHandler(commands *command.Bus, queries *query.Bus) *Handler {
	return &Handler{
		commands: commands,
		queries:  queries,
		now:      func() time.Time { return time.Now().UTC() },
	}
}
