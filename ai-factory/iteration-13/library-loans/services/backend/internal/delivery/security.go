// Package delivery implements the thin OpenAPI + ogen REST edge with fail-closed JWT RBAC.
package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/example/library-loans/services/backend/internal/delivery/oas"
	"github.com/example/library-loans/services/backend/internal/shared/auth"
)

// Auth sentinel errors mapped strictly to opaque 401/403 responses.
var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrForbidden       = errors.New("forbidden")
)

// OperationRoles defines the explicit fail-closed role allowlist for every protected ogen operation.
var OperationRoles = map[oas.OperationName][]string{
	oas.RegisterPatronOperation:      {auth.RoleLibrarian},
	oas.ListPatronsOperation:         {auth.RoleLibrarian},
	oas.GetPatronOperation:           {auth.RoleLibrarian, auth.RolePatron},
	oas.UpdatePatronContactOperation: {auth.RoleLibrarian},
	oas.SuspendPatronOperation:       {auth.RoleLibrarian},
	oas.ReinstatePatronOperation:     {auth.RoleLibrarian},
	oas.ErasePatronOperation:         {auth.RoleLibrarian},

	oas.AddBookOperation:           {auth.RoleLibrarian},
	oas.ListBooksOperation:         {auth.RoleLibrarian, auth.RolePatron, auth.RoleAuditor},
	oas.GetBookOperation:           {auth.RoleLibrarian, auth.RolePatron, auth.RoleAuditor},
	oas.UpdateBookOperation:        {auth.RoleLibrarian},
	oas.AddCopyOperation:           {auth.RoleLibrarian},
	oas.ListCopiesOperation:        {auth.RoleLibrarian, auth.RolePatron, auth.RoleAuditor},
	oas.GetCopyOperation:           {auth.RoleLibrarian, auth.RolePatron, auth.RoleAuditor},
	oas.ReleaseQuarantineOperation: {auth.RoleLibrarian},
	oas.RetireCopyOperation:        {auth.RoleLibrarian},

	oas.CheckoutCopyOperation: {auth.RoleLibrarian},
	oas.ListLoansOperation:    {auth.RoleLibrarian, auth.RoleAuditor, auth.RolePatron},
	oas.GetLoanOperation:      {auth.RoleLibrarian, auth.RoleAuditor, auth.RolePatron},
	oas.ReturnCopyOperation:   {auth.RoleLibrarian},

	oas.ListFinesOperation: {auth.RoleLibrarian, auth.RoleAuditor, auth.RolePatron},
	oas.GetFineOperation:   {auth.RoleLibrarian, auth.RoleAuditor, auth.RolePatron},
	oas.PayFineOperation:   {auth.RoleLibrarian},
	oas.WaiveFineOperation: {auth.RoleLibrarian},

	oas.ListReturnAuditLogsOperation: {auth.RoleLibrarian, auth.RoleAuditor},
}

// PublicOperations lists the only operations permitted without authentication.
var PublicOperations = map[oas.OperationName]bool{
	oas.HealthzOperation: true,
	oas.ReadyzOperation:  true,
}

type jwtClaims struct {
	Roles []string `json:"roles"`
	jwt.RegisteredClaims
}

// JWTSecurityHandler verifies HS256 JWT Bearer tokens and enforces OperationRoles fail-closed.
type JWTSecurityHandler struct {
	secret   []byte
	issuer   string
	audience string
}

// NewJWTSecurityHandler creates a strict HS256 JWT Bearer security handler.
func NewJWTSecurityHandler(secret []byte, issuer, audience string) *JWTSecurityHandler {
	return &JWTSecurityHandler{
		secret:   append([]byte(nil), secret...),
		issuer:   issuer,
		audience: audience,
	}
}

// HandleBearerAuth verifies the JWT signature, issuer, audience, expiry (30s skew), and role allowlist.
func (h *JWTSecurityHandler) HandleBearerAuth(ctx context.Context, op oas.OperationName, t oas.BearerAuth) (context.Context, error) {
	raw := strings.TrimSpace(t.Token)
	if raw == "" {
		return nil, ErrUnauthenticated
	}
	parsed := &jwtClaims{}
	tok, err := jwt.ParseWithClaims(
		raw,
		parsed,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return h.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(h.issuer),
		jwt.WithAudience(h.audience),
		jwt.WithLeeway(30*time.Second),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !tok.Valid || strings.TrimSpace(parsed.Subject) == "" {
		return nil, ErrUnauthenticated
	}

	claims := auth.Claims{
		Subject: strings.TrimSpace(parsed.Subject),
		Roles:   parsed.Roles,
	}

	allowed, ok := OperationRoles[op]
	if !ok {
		return nil, ErrForbidden
	}
	authorized := false
	for _, r := range allowed {
		if claims.HasRole(r) {
			authorized = true
			break
		}
	}
	if !authorized {
		return nil, ErrForbidden
	}
	return auth.WithClaims(ctx, claims), nil
}

func isPatronOnly(c auth.Claims) bool {
	return c.HasRole(auth.RolePatron) && !c.HasRole(auth.RoleLibrarian) && !c.HasRole(auth.RoleAuditor)
}

func isPatronWithoutLibrarian(c auth.Claims) bool {
	return c.HasRole(auth.RolePatron) && !c.HasRole(auth.RoleLibrarian)
}
