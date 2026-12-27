// Package auth holds immutable caller claims and role constants shared across boundaries.
package auth

import (
	"context"
	"slices"
)

// Canonical role names matching specs/infra.md.
const (
	RoleLibrarian = "librarian"
	RolePatron    = "patron"
	RoleAuditor   = "auditor"
)

// Claims represents verified caller identity extracted at the edge.
type Claims struct {
	Subject string
	Roles   []string
}

// HasRole reports whether the caller possesses the named role.
func (c Claims) HasRole(role string) bool {
	return slices.Contains(c.Roles, role)
}

type claimsCtxKey struct{}

// WithClaims stores verified caller claims in ctx.
func WithClaims(ctx context.Context, c Claims) context.Context {
	return context.WithValue(ctx, claimsCtxKey{}, c)
}

// ClaimsFromContext retrieves verified caller claims from ctx.
func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsCtxKey{}).(Claims)
	return c, ok
}

// ActorFromContext returns the canonical actor label for tracing.
func ActorFromContext(ctx context.Context) string {
	c, ok := ClaimsFromContext(ctx)
	if !ok {
		return ""
	}
	if c.HasRole(RoleLibrarian) {
		return "Librarian"
	}
	if c.HasRole(RoleAuditor) {
		return "Auditor"
	}
	if c.HasRole(RolePatron) {
		return "Patron"
	}
	return ""
}
