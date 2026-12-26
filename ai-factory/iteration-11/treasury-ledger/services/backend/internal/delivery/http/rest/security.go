package rest

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/gen"
)

// ErrUnauthorized indicates missing or invalid bearer credentials.
var ErrUnauthorized = errors.New("unauthorized")

// BearerSecurityHandler enforces fail-closed constant-time bearer token auth.
type BearerSecurityHandler struct {
	token []byte
}

// NewBearerSecurityHandler creates a BearerSecurityHandler requiring expectedToken.
func NewBearerSecurityHandler(expectedToken string) *BearerSecurityHandler {
	return &BearerSecurityHandler{token: []byte(expectedToken)}
}

// HandleBearerAuth checks the presented bearer token against the configured token.
func (s *BearerSecurityHandler) HandleBearerAuth(_ context.Context, _ gen.OperationName, t gen.BearerAuth) (context.Context, error) {
	if len(s.token) == 0 || subtle.ConstantTimeCompare([]byte(t.Token), s.token) != 1 {
		return nil, ErrUnauthorized
	}
	return context.Background(), nil
}
