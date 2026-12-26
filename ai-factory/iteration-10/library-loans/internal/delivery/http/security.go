package httpdelivery

import (
	"context"
	"crypto/subtle"
	"errors"

	ogenapi "library-loans/internal/delivery/http/ogen"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

type roleKey struct{}

const RoleLibrarian = "librarian"

// SecurityHandler implements ogenapi.SecurityHandler with fail-closed bearer
// token verification and an explicit operation-to-role table.
type SecurityHandler struct {
	expectedToken []byte
	opRoles       map[string]string
}

func NewSecurityHandler(apiToken string) *SecurityHandler {
	return &SecurityHandler{
		expectedToken: []byte(apiToken),
		opRoles: map[string]string{
			ogenapi.RegisterPatronOperation:         RoleLibrarian,
			ogenapi.GetPatronByEmailOperation:       RoleLibrarian,
			ogenapi.GetPatronOperation:              RoleLibrarian,
			ogenapi.ErasePatronOperation:            RoleLibrarian,
			ogenapi.LiftPatronSuspensionOperation:   RoleLibrarian,
			ogenapi.UpdatePatronContactOperation:    RoleLibrarian,
			ogenapi.RegisterCopyOperation:           RoleLibrarian,
			ogenapi.GetCopyOperation:                RoleLibrarian,
			ogenapi.OpenLoanOperation:               RoleLibrarian,
			ogenapi.GetLoanOperation:                RoleLibrarian,
			ogenapi.ReturnLoanOperation:             RoleLibrarian,
			ogenapi.ListLateFeesByLoanOperation:     RoleLibrarian,
			ogenapi.ListAuditEntriesByLoanOperation: RoleLibrarian,
			ogenapi.PayLateFeeOperation:             RoleLibrarian,
		},
	}
}

func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, operationName ogenapi.OperationName, t ogenapi.BearerAuth) (context.Context, error) {
	if len(s.expectedToken) == 0 || subtle.ConstantTimeCompare([]byte(t.Token), s.expectedToken) != 1 {
		return ctx, ErrUnauthorized
	}
	requiredRole, ok := s.opRoles[operationName]
	if !ok || requiredRole == "" {
		return ctx, ErrForbidden
	}
	return context.WithValue(ctx, roleKey{}, requiredRole), nil
}
