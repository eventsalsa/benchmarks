package deliveryhttp

import (
	"context"
	"net/http"
	"strings"
)

// Actor roles accepted at the HTTP delivery edge.
const (
	RoleEmployee   = "employee"
	RoleManager    = "manager"
	RoleFinanceOps = "finance_ops"
)

// Actor identifies the authenticated caller derived from request headers.
type Actor struct {
	ID   string
	Role string
}

type actorContextKey struct{}

// ActorFromContext returns the authenticated HTTP actor stored on ctx.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	if ctx == nil {
		return Actor{}, false
	}
	actor, ok := ctx.Value(actorContextKey{}).(Actor)
	return actor, ok
}

func authenticate(w http.ResponseWriter, r *http.Request) (Actor, context.Context, bool) {
	actor := Actor{
		ID:   strings.TrimSpace(r.Header.Get("X-Actor-ID")),
		Role: strings.TrimSpace(r.Header.Get("X-Actor-Role")),
	}
	if actor.ID == "" || !validRole(actor.Role) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return Actor{}, nil, false
	}
	ctx := context.WithValue(r.Context(), actorContextKey{}, actor)
	return actor, ctx, true
}

func requireRole(w http.ResponseWriter, actor Actor, roles ...string) bool {
	for _, role := range roles {
		if actor.Role == role {
			return true
		}
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
	return false
}

func validRole(role string) bool {
	switch role {
	case RoleEmployee, RoleManager, RoleFinanceOps:
		return true
	default:
		return false
	}
}
