package http

import (
	"fmt"
	stdhttp "net/http"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

type httpHandler struct {
	commandBus *command.Bus
	queryBus   *query.Bus
	clock      func() time.Time
}

// Server adapts the generated ogen server to net/http.
type Server struct {
	handler stdhttp.Handler
}

// NewServer constructs the lending HTTP delivery handler over the wired buses.
func NewServer(
	commandBus *command.Bus,
	queryBus *query.Bus,
	tokens map[string]TokenPrincipal,
	clock func() time.Time,
) (*Server, error) {
	if commandBus == nil {
		return nil, fmt.Errorf("command bus is required")
	}
	if queryBus == nil {
		return nil, fmt.Errorf("query bus is required")
	}
	if clock == nil {
		clock = time.Now
	}
	security, err := NewSecurityHandler(tokens)
	if err != nil {
		return nil, err
	}
	handler := &httpHandler{
		commandBus: commandBus,
		queryBus:   queryBus,
		clock:      clock,
	}
	apiServer, err := api.NewServer(handler, security)
	if err != nil {
		return nil, fmt.Errorf("create ogen server: %w", err)
	}
	return &Server{handler: apiServer}, nil
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	s.handler.ServeHTTP(w, r)
}
