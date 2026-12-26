package delivery

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

const (
	RoleLibrarian = "librarian"
	RoleManager   = "manager"
)

type roleContextKey struct{}

var (
	errUnauthorized = errors.New("unauthorized")
	errForbidden    = errors.New("forbidden")
)

type SecurityHandler struct {
	librarianToken []byte
	managerToken   []byte
}

func NewSecurityHandler(librarianToken, managerToken string) *SecurityHandler {
	return &SecurityHandler{
		librarianToken: []byte(librarianToken),
		managerToken:   []byte(managerToken),
	}
}

func roleFromContext(ctx context.Context) string {
	r, _ := ctx.Value(roleContextKey{}).(string)
	return r
}

func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, op oas.OperationName, t oas.BearerAuth) (context.Context, error) {
	presented := []byte(t.GetToken())
	var role string
	if len(s.managerToken) > 0 && subtle.ConstantTimeCompare(presented, s.managerToken) == 1 {
		role = RoleManager
	} else if len(s.librarianToken) > 0 && subtle.ConstantTimeCompare(presented, s.librarianToken) == 1 {
		role = RoleLibrarian
	} else {
		return nil, errUnauthorized
	}

	// Explicit fail-closed operation-to-role check: manager-only operations reject librarians.
	if op == oas.LiftPatronSuspensionOperation && role != RoleManager {
		return nil, errForbidden
	}

	return context.WithValue(ctx, roleContextKey{}, role), nil
}
