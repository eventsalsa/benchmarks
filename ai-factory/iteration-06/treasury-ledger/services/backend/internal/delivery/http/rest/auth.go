package rest

import (
	"context"
	"net/http"
	"strings"
)

// Actor is the authenticated caller identity derived from edge headers.
type Actor struct {
	Role string
	ID   string
}

// Supported actor roles declared in specs/actors.choreo.
const (
	RoleEmployee        = "Employee"
	RoleApprover        = "Approver"
	RoleFinanceOperator = "FinanceOperator"
)

const (
	headerActorRole = "X-Actor-Role"
	headerActorID   = "X-Actor-ID"
)

type actorContextKey struct{}

func withActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

// ActorFromContext returns the authenticated actor attached by authMiddleware.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	if ctx == nil {
		return Actor{}, false
	}
	actor, ok := ctx.Value(actorContextKey{}).(Actor)
	return actor, ok
}

// ActorRoleFromContext returns the authenticated role or empty string when absent.
func ActorRoleFromContext(ctx context.Context) string {
	actor, ok := ActorFromContext(ctx)
	if !ok {
		return ""
	}
	return actor.Role
}

func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := strings.TrimSpace(r.Header.Get(headerActorRole))
		id := strings.TrimSpace(r.Header.Get(headerActorID))
		if role == "" || id == "" {
			writeError(w, http.StatusUnauthorized, "missing actor authentication headers")
			return
		}
		if !isKnownRole(role) {
			writeError(w, http.StatusForbidden, "unknown actor role")
			return
		}
		next.ServeHTTP(w, r.WithContext(withActor(r.Context(), Actor{Role: role, ID: id})))
	})
}

func isKnownRole(role string) bool {
	switch role {
	case RoleEmployee, RoleApprover, RoleFinanceOperator:
		return true
	default:
		return false
	}
}

func requireRole(w http.ResponseWriter, r *http.Request, role string) (Actor, bool) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing actor authentication headers")
		return Actor{}, false
	}
	if actor.Role != role {
		writeError(w, http.StatusForbidden, "actor role is not permitted for this operation")
		return Actor{}, false
	}
	return actor, true
}
