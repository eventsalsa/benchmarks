package http

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

// Supported roles.
const (
	RoleLibrarian = "librarian"
	RolePatron    = "patron"
)

// Authentication and authorization failures handled at the HTTP edge.
var (
	ErrUnauthorized = errors.New("http delivery: unauthorized")
	ErrForbidden    = errors.New("http delivery: forbidden")
)

// TokenPrincipal maps an opaque bearer token to a role and subject identifier.
type TokenPrincipal struct {
	Role      string
	SubjectID string
}

// Principal is the authenticated caller stored on the request context.
type Principal struct {
	Role      string
	SubjectID string
}

type principalContextKey struct{}

// WithPrincipal attaches an authenticated principal to ctx.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

// PrincipalFromContext returns the authenticated principal attached by the security handler.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	if ctx == nil {
		return Principal{}, false
	}
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

// SecurityHandler validates bearer tokens and enforces operation roles before command dispatch.
type SecurityHandler struct {
	tokens map[string]TokenPrincipal
}

// NewSecurityHandler constructs a SecurityHandler from configured opaque tokens.
func NewSecurityHandler(tokens map[string]TokenPrincipal) (*SecurityHandler, error) {
	if len(tokens) == 0 {
		return nil, fmt.Errorf("at least one auth token is required")
	}
	copied := make(map[string]TokenPrincipal, len(tokens))
	for token, principal := range tokens {
		if strings.TrimSpace(token) == "" {
			return nil, fmt.Errorf("auth token must not be empty")
		}
		switch principal.Role {
		case RoleLibrarian:
		case RolePatron:
			if _, err := uuid.Parse(principal.SubjectID); err != nil {
				return nil, fmt.Errorf("patron subject %q must be a UUID: %w", principal.SubjectID, err)
			}
		default:
			return nil, fmt.Errorf("unsupported role %q", principal.Role)
		}
		if strings.TrimSpace(principal.SubjectID) == "" {
			return nil, fmt.Errorf("subject_id must not be empty")
		}
		copied[token] = principal
	}
	return &SecurityHandler{tokens: copied}, nil
}

// HandleBearerAuth authenticates the token and authorizes the operation role.
func (h *SecurityHandler) HandleBearerAuth(
	ctx context.Context,
	operationName api.OperationName,
	req api.BearerAuth,
) (context.Context, error) {
	token := strings.TrimSpace(req.Token)
	if token == "" {
		return ctx, ErrUnauthorized
	}
	tokenPrincipal, ok := h.tokens[token]
	if !ok {
		return ctx, ErrUnauthorized
	}
	if err := authorizeOperation(operationName, tokenPrincipal.Role); err != nil {
		return ctx, err
	}
	return WithPrincipal(ctx, Principal{
		Role:      tokenPrincipal.Role,
		SubjectID: tokenPrincipal.SubjectID,
	}), nil
}

func authorizeOperation(operationName api.OperationName, role string) error {
	switch operationName {
	case api.RegisterCopyOperation:
		if role != RoleLibrarian {
			return ErrForbidden
		}
	case api.CheckoutCopyOperation,
		api.ReturnCopyOperation,
		api.ReserveCopyOperation,
		api.CancelReservationOperation:
		if role != RolePatron {
			return ErrForbidden
		}
	case api.ListCatalogOperation,
		api.GetCatalogEntryOperation,
		api.ListLateFeesOperation,
		api.GetLateFeeOperation,
		api.ListReservationsOperation,
		api.GetPatronLateFeeSummaryOperation:
		if role != RoleLibrarian && role != RolePatron {
			return ErrForbidden
		}
	default:
		return ErrForbidden
	}
	return nil
}
