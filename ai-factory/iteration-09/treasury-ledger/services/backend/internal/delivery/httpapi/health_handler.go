package httpapi

import (
	"context"

	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

// GetHealth implements GET /healthz.
func (h *Handler) GetHealth(context.Context) (*ogen.HealthResponse, error) {
	return &ogen.HealthResponse{Status: ogen.HealthResponseStatusOk}, nil
}
