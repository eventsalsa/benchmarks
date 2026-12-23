package consultation

import (
	"context"

	ogen "clinicqueue.dev/backend/internal/delivery/http/consultation/ogen"
)

func (h *Handler) Health(context.Context) (*ogen.HealthResponse, error) {
	return &ogen.HealthResponse{Status: "ok"}, nil
}
