package http

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

const (
	RoleReceptionist = "Receptionist"
	RoleNurse        = "Nurse"
	RolePhysician    = "Physician"
)

type Principal struct {
	Role  string
	Actor string
}

type principalKey struct{}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	if ctx == nil {
		return Principal{}, false
	}
	principal, ok := ctx.Value(principalKey{}).(Principal)
	return principal, ok
}

func requireRoles(next http.HandlerFunc, allowed ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role := strings.TrimSpace(r.Header.Get("X-Clinic-Role"))
		actor := strings.TrimSpace(r.Header.Get("X-Clinic-Actor"))
		if role == "" || actor == "" {
			writeErrorJSON(w, http.StatusUnauthorized, "missing X-Clinic-Role or X-Clinic-Actor header")
			return
		}
		if !isKnownRole(role) || !slices.Contains(allowed, role) {
			writeErrorJSON(w, http.StatusForbidden, "role is not permitted for this endpoint")
			return
		}
		ctx := context.WithValue(r.Context(), principalKey{}, Principal{Role: role, Actor: actor})
		next(w, r.WithContext(ctx))
	}
}

func isKnownRole(role string) bool {
	return role == RoleReceptionist || role == RoleNurse || role == RolePhysician
}
