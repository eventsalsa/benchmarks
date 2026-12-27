package delivery

import (
	"context"

	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

// Healthz implements the unauthenticated liveness probe.
func (s *Server) Healthz(_ context.Context) (*oas.HealthStatus, error) {
	return &oas.HealthStatus{Status: "ok"}, nil
}

// Readyz implements the unauthenticated readiness probe.
func (s *Server) Readyz(ctx context.Context) (oas.ReadyzRes, error) {
	if s.readyFn != nil {
		if err := s.readyFn(ctx); err != nil {
			if s.logger != nil {
				s.logger.Warn("readiness check failed", "error", err)
			}
			return &oas.ReadyzServiceUnavailable{Status: "not_ready"}, nil
		}
	}
	return &oas.ReadyzOK{Status: "ready"}, nil
}
