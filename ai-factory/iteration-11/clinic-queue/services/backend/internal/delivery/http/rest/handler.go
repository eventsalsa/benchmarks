package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

// Server implements gen.Handler by delegating strictly to wired CQRS command and query buses.
type Server struct {
	receptionCmd   *command.Bus
	receptionQuery *query.Bus
	consultCmd     *command.Bus
	consultQuery   *query.Bus
}

// NewServer constructs Server with wired buses from bootstrap.
func NewServer(
	receptionCmd *command.Bus,
	receptionQuery *query.Bus,
	consultCmd *command.Bus,
	consultQuery *query.Bus,
) *Server {
	return &Server{
		receptionCmd:   receptionCmd,
		receptionQuery: receptionQuery,
		consultCmd:     consultCmd,
		consultQuery:   consultQuery,
	}
}

// Healthz returns service liveness status.
func (s *Server) Healthz(_ context.Context) (*gen.HealthResponse, error) {
	return &gen.HealthResponse{Status: "ok"}, nil
}

func fmtTS(ts *timestamppb.Timestamp) string {
	if ts == nil || !ts.IsValid() {
		return ""
	}
	return ts.AsTime().UTC().Format(time.RFC3339)
}

func optString(v string) gen.OptString {
	if v == "" {
		return gen.OptString{}
	}
	return gen.NewOptString(v)
}

var _ gen.Handler = (*Server)(nil)
