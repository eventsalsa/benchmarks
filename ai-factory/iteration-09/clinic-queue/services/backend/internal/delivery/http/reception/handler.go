package reception

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

type Handler struct {
	commands *command.Bus
	queries  *query.Bus
	kioskKey []byte
	now      func() time.Time
}

func NewHandler(commands *command.Bus, queries *query.Bus, kioskKey []byte) *Handler {
	return &Handler{
		commands: commands,
		queries:  queries,
		kioskKey: kioskKey,
		now:      func() time.Time { return time.Now().UTC() },
	}
}
