package httpdelivery

import (
	"context"
	"time"

	ogenapi "library-loans/internal/delivery/http/ogen"
)

func (h *Handler) Healthz(_ context.Context) (*ogenapi.StatusResponse, error) {
	return &ogenapi.StatusResponse{Status: "ok"}, nil
}

func (h *Handler) Readyz(ctx context.Context) (ogenapi.ReadyzRes, error) {
	if h.readyCheck != nil {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := h.readyCheck(pingCtx); err != nil {
			return &ogenapi.ErrorResponse{Error: "not ready"}, nil
		}
	}
	return &ogenapi.StatusResponse{Status: "ready"}, nil
}
