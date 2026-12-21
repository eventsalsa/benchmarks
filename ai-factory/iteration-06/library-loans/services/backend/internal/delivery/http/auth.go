package httpdelivery

import (
	"context"
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"
)

const (
	RoleLibrarian = "librarian"
	RolePatron    = "patron"

	HeaderActorRole = "X-Actor-Role"
	HeaderActorID   = "X-Actor-ID"
)

type Config struct {
	BearerToken string
}

type Actor struct {
	ID   string
	Role string
}

type actorContextKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

func ActorFromContext(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(actorContextKey{}).(Actor)
	return actor, ok
}

type authenticator struct {
	bearerToken string
}

func (a *authenticator) protect(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerToken(r)
			if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(a.bearerToken)) != 1 {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			role := strings.TrimSpace(r.Header.Get(HeaderActorRole))
			actorID := strings.TrimSpace(r.Header.Get(HeaderActorID))
			if actorID == "" || (role != RoleLibrarian && role != RolePatron) {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if !slices.Contains(allowedRoles, role) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			ctx := WithActor(r.Context(), Actor{ID: actorID, Role: role})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return "", false
	}
	return token, true
}
