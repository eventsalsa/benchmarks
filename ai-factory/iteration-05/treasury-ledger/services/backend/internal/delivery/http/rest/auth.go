package rest

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

type Role string

const (
	RoleEmployee        Role = "Employee"
	RoleFinanceApprover Role = "FinanceApprover"
)

type Actor struct {
	ID   string
	Role Role
}

type actorContextKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

func ActorFromContext(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(actorContextKey{}).(Actor)
	return actor, ok
}

type authError struct {
	status  int
	message string
}

func (e *authError) Error() string {
	return e.message
}

func authorize(r *http.Request, allowed ...Role) (Actor, error) {
	actorID := strings.TrimSpace(r.Header.Get("X-Actor-ID"))
	if actorID == "" {
		return Actor{}, &authError{status: http.StatusUnauthorized, message: "missing X-Actor-ID header"}
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return Actor{}, &authError{status: http.StatusUnauthorized, message: "invalid X-Actor-ID header"}
	}
	rawRole := strings.TrimSpace(r.Header.Get("X-Actor-Role"))
	if rawRole == "" {
		return Actor{}, &authError{status: http.StatusUnauthorized, message: "missing X-Actor-Role header"}
	}
	role := Role(rawRole)
	if role != RoleEmployee && role != RoleFinanceApprover {
		return Actor{}, &authError{status: http.StatusUnauthorized, message: "invalid X-Actor-Role header"}
	}
	for _, candidate := range allowed {
		if role == candidate {
			return Actor{ID: actorID, Role: role}, nil
		}
	}
	return Actor{}, &authError{status: http.StatusForbidden, message: "actor role is not permitted for this operation"}
}
