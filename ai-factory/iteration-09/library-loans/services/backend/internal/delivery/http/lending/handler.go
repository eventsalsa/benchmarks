package lendinghttp

import (
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"example.com/library-lending/backend/internal/component/lending/public"
	"example.com/library-lending/backend/internal/delivery/http/lending/ogen"
	"github.com/google/uuid"
)

// Handler implements the generated OpenAPI server interface and bearer security over the CQRS buses.
type Handler struct {
	commands *command.Bus
	queries  *query.Bus
	auth     *authenticator
}

func NewHandler(commandBus *command.Bus, queryBus *query.Bus, tokens map[string][]string) (*Handler, error) {
	if commandBus == nil || queryBus == nil {
		return nil, fmt.Errorf("command and query buses are required")
	}
	auth, err := newAuthenticator(tokens)
	if err != nil {
		return nil, err
	}
	return &Handler{commands: commandBus, queries: queryBus, auth: auth}, nil
}

func NewServer(commandBus *command.Bus, queryBus *query.Bus, tokens map[string][]string) (*ogen.Server, error) {
	handler, err := NewHandler(commandBus, queryBus, tokens)
	if err != nil {
		return nil, err
	}
	return ogen.NewServer(handler, handler.auth)
}

func canonicalUUID(id string) (string, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", public.ErrInvalidInput
	}
	return parsed.String(), nil
}

func optionalUUID(id ogen.OptString) (string, error) {
	if value, ok := id.Get(); ok {
		return canonicalUUID(value)
	}
	return uuid.NewString(), nil
}

func timestampOrNow(ts ogen.OptDateTime) time.Time {
	if value, ok := ts.Get(); ok {
		return value.UTC()
	}
	return time.Now().UTC()
}
