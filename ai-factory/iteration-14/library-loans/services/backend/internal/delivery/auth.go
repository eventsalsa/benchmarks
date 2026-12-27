package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

const (
	// RoleManager grants full operational access plus exclusive authority over ReinstatePatron, OverrideSuspension, and WaiveFine.
	RoleManager = "manager"
	// RoleLibrarian grants routine operational access (excluding ReinstatePatron, OverrideSuspension, and WaiveFine).
	RoleLibrarian = "librarian"
	// RolePatron grants read-only access to catalog copies and the caller's own profile, loans, and fines.
	RolePatron = "patron"
)

var (
	// ErrUnauthenticated maps to HTTP 401.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrForbidden maps to HTTP 403.
	ErrForbidden = errors.New("forbidden")
)

// Principal identifies the authenticated caller extracted from a verified HS256 JWT.
type Principal struct {
	Sub  string
	Role string
}

type principalCtxKey struct{}

// PrincipalFromContext returns the authenticated Principal if present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalCtxKey{}).(Principal)
	return p, ok
}

// operationAllowedRoles declares explicit per-operation role access for every protected ogen operation.
// Fails closed: any operation missing from this map is denied with 403.
var operationAllowedRoles = map[string][]string{
	openapi.RegisterPatronOperation:            {RoleLibrarian, RoleManager},
	openapi.ListPatronsOperation:               {RoleLibrarian, RoleManager},
	openapi.GetPatronOperation:                 {RoleLibrarian, RoleManager, RolePatron},
	openapi.UpdatePatronContactOperation:       {RoleLibrarian, RoleManager},
	openapi.SuspendPatronOperation:             {RoleLibrarian, RoleManager},
	openapi.ReinstatePatronOperation:           {RoleManager},
	openapi.OverrideSuspensionOperation:        {RoleManager},
	openapi.ErasePatronDataOperation:           {RoleLibrarian, RoleManager},
	openapi.RegisterCopyOperation:              {RoleLibrarian, RoleManager},
	openapi.ListCopiesOperation:                {RoleLibrarian, RoleManager, RolePatron},
	openapi.GetCopyOperation:                   {RoleLibrarian, RoleManager, RolePatron},
	openapi.ReleaseCopyFromQuarantineOperation: {RoleLibrarian, RoleManager},
	openapi.RetireCopyOperation:                {RoleLibrarian, RoleManager},
	openapi.CheckoutCopyOperation:              {RoleLibrarian, RoleManager},
	openapi.GetLoanOperation:                   {RoleLibrarian, RoleManager, RolePatron},
	openapi.ReturnCopyOperation:                {RoleLibrarian, RoleManager},
	openapi.ListPatronLoansOperation:           {RoleLibrarian, RoleManager, RolePatron},
	openapi.GetFineOperation:                   {RoleLibrarian, RoleManager, RolePatron},
	openapi.ListPatronFinesOperation:           {RoleLibrarian, RoleManager, RolePatron},
	openapi.PayFineOperation:                   {RoleLibrarian, RoleManager},
	openapi.WaiveFineOperation:                 {RoleManager},
	openapi.ListAuditRecordsOperation:          {RoleLibrarian, RoleManager},
}

// JWTSecurityHandler verifies HS256 bearer tokens and enforces explicit operation-to-role authorization.
type JWTSecurityHandler struct {
	signingKey []byte
}

var _ openapi.SecurityHandler = (*JWTSecurityHandler)(nil)

// NewJWTSecurityHandler constructs an HS256 JWT security handler with the given secret key.
func NewJWTSecurityHandler(signingKey []byte) (*JWTSecurityHandler, error) {
	if len(signingKey) == 0 {
		return nil, errors.New("auth signing key must not be empty")
	}
	cp := make([]byte, len(signingKey))
	copy(cp, signingKey)
	return &JWTSecurityHandler{signingKey: cp}, nil
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// HandleBearerAuth parses and verifies the JWT bearer token and authorizes operationName.
func (s *JWTSecurityHandler) HandleBearerAuth(ctx context.Context, operationName openapi.OperationName, t openapi.BearerAuth) (context.Context, error) {
	raw := strings.TrimSpace(t.Token)
	if raw == "" {
		return ctx, ErrUnauthenticated
	}
	var c claims
	token, err := jwt.ParseWithClaims(raw, &c, func(tok *jwt.Token) (any, error) {
		if _, ok := tok.Method.(*jwt.SigningMethodHMAC); !ok || tok.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.signingKey, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid {
		return ctx, ErrUnauthenticated
	}
	sub := strings.TrimSpace(c.Subject)
	role := strings.TrimSpace(c.Role)
	if sub == "" || (role != RoleManager && role != RoleLibrarian && role != RolePatron) {
		return ctx, ErrUnauthenticated
	}

	allowed, ok := operationAllowedRoles[operationName]
	if !ok {
		return ctx, ErrForbidden
	}
	permitted := false
	for _, r := range allowed {
		if r == role {
			permitted = true
			break
		}
	}
	if !permitted {
		return ctx, ErrForbidden
	}
	return context.WithValue(ctx, principalCtxKey{}, Principal{Sub: sub, Role: role}), nil
}

func requireSelfOrStaff(ctx context.Context, targetPatronID string) bool {
	p, ok := PrincipalFromContext(ctx)
	if !ok {
		return false
	}
	if p.Role == RoleLibrarian || p.Role == RoleManager {
		return true
	}
	return p.Role == RolePatron && p.Sub == targetPatronID
}
