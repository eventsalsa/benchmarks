package rest

import (
	"fmt"
	"net/http"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/oapi"
)

// NewHTTPHandler constructs the complete HTTP handler with ogen routing,
// bearer authentication, webhook HMAC verification, and uniform error mapping.
func NewHTTPHandler(h *Handler, bearerToken, webhookSecret string) (http.Handler, error) {
	srv, err := oapi.NewServer(
		h,
		NewSecurityHandler(bearerToken),
		oapi.WithErrorHandler(ErrorHandler),
	)
	if err != nil {
		return nil, fmt.Errorf("create ogen server: %w", err)
	}
	verifier := NewWebhookVerifier(webhookSecret)
	return verifier.VerifyMiddleware(srv), nil
}
