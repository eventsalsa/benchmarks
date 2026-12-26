package httpdelivery

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	ogenapi "library-loans/internal/delivery/http/ogen"
)

type Handler struct {
	cmdBus     *command.Bus
	queryBus   *query.Bus
	readyCheck func(ctx context.Context) error
}

func NewHandler(cmdBus *command.Bus, queryBus *query.Bus, readyCheck func(ctx context.Context) error) *Handler {
	return &Handler{
		cmdBus:     cmdBus,
		queryBus:   queryBus,
		readyCheck: readyCheck,
	}
}

func NewServer(cmdBus *command.Bus, queryBus *query.Bus, apiToken string, readyCheck func(ctx context.Context) error) (*ogenapi.Server, error) {
	h := NewHandler(cmdBus, queryBus, readyCheck)
	sec := NewSecurityHandler(apiToken)
	return ogenapi.NewServer(h, sec, ogenapi.WithErrorHandler(HTTPErrorHandler))
}
