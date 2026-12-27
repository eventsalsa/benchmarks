package delivery

import (
	"context"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

// GetHealthz reports service liveness.
func (*Handler) GetHealthz(_ context.Context) (*gen.HealthStatus, error) {
	return &gen.HealthStatus{Status: "ok"}, nil
}

// GetReadyz reports service readiness after checking dependencies.
func (h *Handler) GetReadyz(ctx context.Context) (*gen.HealthStatus, error) {
	if h.readyFn != nil {
		if err := h.readyFn(ctx); err != nil {
			return &gen.HealthStatus{Status: "degraded"}, err
		}
	}
	return &gen.HealthStatus{Status: "ok"}, nil
}
