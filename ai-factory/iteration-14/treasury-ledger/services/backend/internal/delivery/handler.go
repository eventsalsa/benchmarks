package delivery

import (
	"context"
	"errors"
	"log/slog"
	"math"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
)

// Handler implements openapi.Handler by delegating exclusively to command.Bus and query.Bus.
type Handler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
	logger   *slog.Logger
}

var _ openapi.Handler = (*Handler)(nil)

// NewHandler constructs a thin OpenAPI Handler.
func NewHandler(cmdBus *command.Bus, queryBus *query.Bus, logger *slog.Logger) (*Handler, error) {
	if cmdBus == nil || queryBus == nil {
		return nil, errors.New("delivery: command and query buses are required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		cmdBus:   cmdBus,
		queryBus: queryBus,
		logger:   logger,
	}, nil
}

func actorSubject(ctx context.Context) string {
	a, ok := ActorFromContext(ctx)
	if !ok {
		return ""
	}
	return a.Subject
}

func safeInt32(v int) (int32, bool) {
	if v < 0 || v > math.MaxInt32 {
		return 0, false
	}
	return int32(v), true
}
