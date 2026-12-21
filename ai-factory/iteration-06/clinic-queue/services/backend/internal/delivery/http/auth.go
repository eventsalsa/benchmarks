// Package http exposes clinic-queue HTTP delivery adapters over public buses.
package http

import (
	"context"
	"net/http"
	"strings"
)

// Role names accepted at the HTTP edge.
const (
	RoleReceptionist   = "Receptionist"
	RoleClinician      = "Clinician"
	RolePrivacyOfficer = "PrivacyOfficer"
)

// Identity is an authenticated caller resolved from a bearer token or API key.
type Identity struct {
	Actor string
	Role  string
}

// AuthConfig maps caller tokens/API keys to identities.
type AuthConfig struct {
	Tokens map[string]Identity
}

type identityContextKey struct{}

// ActorFromContext returns the authenticated actor stored by the auth middleware.
func ActorFromContext(ctx context.Context) string {
	identity, ok := ctx.Value(identityContextKey{}).(Identity)
	if !ok {
		return ""
	}
	return identity.Actor
}

// Authenticate requires a valid bearer token or API key before invoking next.
func (a AuthConfig) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := extractToken(r)
		if token == "" {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		identity, ok := a.Tokens[token]
		if !ok || strings.TrimSpace(identity.Role) == "" {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		ctx := context.WithValue(r.Context(), identityContextKey{}, identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireRole authenticates the caller and enforces the required role.
func (a AuthConfig) RequireRole(role string, next http.Handler) http.Handler {
	return a.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := r.Context().Value(identityContextKey{}).(Identity)
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if identity.Role != role {
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// RequireAuthenticated authenticates any valid caller regardless of role.
func (a AuthConfig) RequireAuthenticated(next http.Handler) http.Handler {
	return a.Authenticate(next)
}

func extractToken(r *http.Request) string {
	if header := strings.TrimSpace(r.Header.Get("Authorization")); header != "" {
		parts := strings.SplitN(header, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
		return ""
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}
