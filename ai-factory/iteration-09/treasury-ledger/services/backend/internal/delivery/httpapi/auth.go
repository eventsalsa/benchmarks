package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"

	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

const (
	// RoleCustomer can create and read its own transfers.
	RoleCustomer = "customer"
	// RoleLedgerReader can read ledger postings and balances.
	RoleLedgerReader = "ledger_reader"
	// RoleComplianceReader can read compliance reviews.
	RoleComplianceReader = "compliance_reader"
	// RoleComplianceReviewer can read reviews and record compliance decisions.
	RoleComplianceReviewer = "compliance_reviewer"
)

// Authentication sentinel errors mapped by NewError.
var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrForbidden       = errors.New("forbidden")
)

// TokenUser describes one environment-provisioned bearer token.
type TokenUser struct {
	Token       string
	PrincipalID string
	Role        string
}

// Principal is the authenticated caller attached to request contexts.
type Principal struct {
	PrincipalID string
	Role        string
}

type principalContextKey struct{}

// PrincipalFromContext returns the authenticated principal.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

// Authenticator validates bearer tokens and enforces operation roles.
type Authenticator struct {
	users []TokenUser
}

// NewAuthenticator validates and builds a bearer-token authenticator.
func NewAuthenticator(users []TokenUser) (*Authenticator, error) {
	if len(users) == 0 {
		return nil, fmt.Errorf("at least one API token is required")
	}
	copied := make([]TokenUser, len(users))
	seenTokens := make(map[string]struct{}, len(users))
	for i, user := range users {
		user.Token = strings.TrimSpace(user.Token)
		user.PrincipalID = strings.TrimSpace(user.PrincipalID)
		user.Role = strings.TrimSpace(user.Role)
		if user.Token == "" || user.PrincipalID == "" {
			return nil, fmt.Errorf("token and principal_id are required")
		}
		if _, duplicate := seenTokens[user.Token]; duplicate {
			return nil, fmt.Errorf("duplicate API token configured")
		}
		seenTokens[user.Token] = struct{}{}
		if !supportedRole(user.Role) {
			return nil, fmt.Errorf("unsupported role %q", user.Role)
		}
		copied[i] = user
	}
	return &Authenticator{users: copied}, nil
}

// HandleBearerAuth implements ogen.SecurityHandler.
func (a *Authenticator) HandleBearerAuth(ctx context.Context, operationName ogen.OperationName, auth ogen.BearerAuth) (context.Context, error) {
	var (
		matched TokenUser
		found   bool
	)
	tokenBytes := []byte(auth.Token)
	for _, user := range a.users {
		userBytes := []byte(user.Token)
		if len(userBytes) == len(tokenBytes) && subtle.ConstantTimeCompare(userBytes, tokenBytes) == 1 {
			matched = user
			found = true
		}
	}
	if !found {
		return ctx, ErrUnauthenticated
	}
	allowedRoles, ok := allowedRolesForOperation(operationName)
	if !ok || !roleAllowed(matched.Role, allowedRoles) {
		return ctx, ErrForbidden
	}
	return context.WithValue(ctx, principalContextKey{}, Principal{
		PrincipalID: matched.PrincipalID,
		Role:        matched.Role,
	}), nil
}

func supportedRole(role string) bool {
	switch role {
	case RoleCustomer, RoleLedgerReader, RoleComplianceReader, RoleComplianceReviewer:
		return true
	default:
		return false
	}
}

func roleAllowed(role string, allowed []string) bool {
	for _, candidate := range allowed {
		if role == candidate {
			return true
		}
	}
	return false
}

func allowedRolesForOperation(operationName ogen.OperationName) ([]string, bool) {
	switch operationName {
	case ogen.CreateTransferOperation, ogen.GetTransferOperation:
		return []string{RoleCustomer}, true
	case ogen.GetLedgerPostingOperation, ogen.GetLedgerAccountBalancesOperation:
		return []string{RoleLedgerReader}, true
	case ogen.GetComplianceReviewOperation:
		return []string{RoleComplianceReader, RoleComplianceReviewer}, true
	case ogen.RecordComplianceDecisionOperation:
		return []string{RoleComplianceReviewer}, true
	default:
		return nil, false
	}
}
