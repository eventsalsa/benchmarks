package delivery

import (
	"context"
	"log/slog"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

// ReadyChecker verifies backing dependency readiness for /readyz.
type ReadyChecker func(ctx context.Context) error

// Server implements oas.Handler delegating strictly to CQRS buses.
type Server struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
	readyFn  ReadyChecker
	logger   *slog.Logger
}

var _ oas.Handler = (*Server)(nil)

// NewServer constructs the REST API handler delegating strictly to command.Bus and query.Bus.
func NewServer(cmdBus *command.Bus, queryBus *query.Bus, readyFn ReadyChecker, logger *slog.Logger) *Server {
	return &Server{
		cmdBus:   cmdBus,
		queryBus: queryBus,
		readyFn:  readyFn,
		logger:   logger,
	}
}

// NewHTTPHandler builds the ogen HTTP server with fail-closed security and opaque errors.
func NewHTTPHandler(srv *Server, sec *JWTSecurityHandler, logger *slog.Logger) (http.Handler, error) {
	return oas.NewServer(
		srv,
		sec,
		oas.WithErrorHandler(NewErrorHandler(logger)),
	)
}
