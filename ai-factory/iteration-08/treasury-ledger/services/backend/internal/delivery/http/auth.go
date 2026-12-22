package http

import (
	"context"
	"errors"

	"treasury-ledger/backend/internal/delivery/http/gen"
)

// Role identifies the caller role enforced at the HTTP delivery edge.
type Role string

const (
	RoleEmployee   Role = "employee"
	RoleManager    Role = "manager"
	RoleFinanceOps Role = "finance_ops"
)

// Principal is the authenticated caller extracted from a Bearer token.
type Principal struct {
	ID   string
	Role Role
}

type principalContextKey struct{}

var (
	errInvalidToken = errors.New("invalid bearer token")
	errForbidden    = errors.New("forbidden")
)

// BearerAuthenticator validates statically configured bearer tokens and injects the principal.
type BearerAuthenticator struct {
	tokens map[string]Principal
}

var _ gen.SecurityHandler = (*BearerAuthenticator)(nil)

// NewBearerAuthenticator constructs a bearer token authenticator from token -> principal mappings.
func NewBearerAuthenticator(tokens map[string]Principal) *BearerAuthenticator {
	return &BearerAuthenticator{tokens: tokens}
}

// HandleBearerAuth validates the presented token and stores the principal on ctx.
func (a *BearerAuthenticator) HandleBearerAuth(ctx context.Context, _ gen.OperationName, t gen.BearerAuth) (context.Context, error) {
	principal, ok := a.tokens[t.Token]
	if !ok {
		return ctx, errInvalidToken
	}
	return context.WithValue(ctx, principalContextKey{}, principal), nil
}

func principalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

func requireAuthenticated(ctx context.Context) (Principal, error) {
	principal, ok := principalFromContext(ctx)
	if !ok {
		return Principal{}, errForbidden
	}
	return principal, nil
}

func requireRole(ctx context.Context, role Role) (Principal, error) {
	principal, err := requireAuthenticated(ctx)
	if err != nil {
		return Principal{}, err
	}
	if principal.Role != role {
		return Principal{}, errForbidden
	}
	return principal, nil
}
