package http

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

const (
	headerActorRole = "X-Actor-Role"
	headerActorID   = "X-Actor-Id"
	roleLibrarian   = "librarian"
	rolePatron      = "patron"
)

type actor struct {
	role string
	id   string
}

func (a actor) claimActorID(supplied string) (string, error) {
	trimmed := strings.TrimSpace(supplied)
	if trimmed != "" && trimmed != a.id {
		return "", errForbidden
	}
	return a.id, nil
}

type actorContextKey struct{}

func withActorRole(next http.Handler, allowed ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := strings.TrimSpace(r.Header.Get(headerActorRole))
		id := strings.TrimSpace(r.Header.Get(headerActorID))
		if (role != roleLibrarian && role != rolePatron) || id == "" {
			writeError(w, errUnauthorized)
			return
		}
		if !slices.Contains(allowed, role) {
			writeError(w, errForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), actorContextKey{}, actor{role: role, id: id})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func actorFromContext(ctx context.Context) actor {
	value, _ := ctx.Value(actorContextKey{}).(actor)
	return value
}
