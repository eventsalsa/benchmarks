// Package delivery implements the HTTP/REST edge (ogen handlers, JWT RBAC,
// and HMAC-SHA256 webhook verification) delegating strictly to CQRS buses
// and */public contracts.
package delivery

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

const (
	// RoleTreasuryOperator grants read and write access to transfers and ledger operations.
	RoleTreasuryOperator = "treasury_operator"
	// RoleTreasuryApprover grants dual-control approval, rejection, reversal, and read access.
	RoleTreasuryApprover = "treasury_approver"
	// RoleFinanceViewer grants read-only access to transfers, accounts, balances, and ledger entries.
	RoleFinanceViewer = "finance_viewer"
)

var (
	// ErrUnauthenticated indicates missing, malformed, or invalid bearer credentials.
	ErrUnauthenticated = errors.New("unauthorized")
	// ErrForbidden indicates authenticated credentials lack the required role.
	ErrForbidden = errors.New("forbidden")
)

type claimsCtxKey struct{}

// Principal holds the verified caller identity extracted from a JWT.
type Principal struct {
	Subject string
	Roles   []string
}

// PrincipalFromContext retrieves the authenticated Principal from ctx.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(claimsCtxKey{}).(Principal)
	return p, ok
}

// OperationAllowedRoles maps every protected OpenAPI operation to its allowed roles.
// Any operation absent from this map fails closed with ErrForbidden.
var OperationAllowedRoles = map[gen.OperationName][]string{
	gen.CreateTransferOperation:    {RoleTreasuryOperator},
	gen.ApproveTransferOperation:   {RoleTreasuryApprover},
	gen.RejectTransferOperation:    {RoleTreasuryApprover},
	gen.ReverseTransferOperation:   {RoleTreasuryApprover},
	gen.CancelTransferOperation:    {RoleTreasuryOperator},
	gen.GetTransferOperation:       {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer},
	gen.ListTransfersOperation:     {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer},
	gen.OpenAccountOperation:       {RoleTreasuryOperator},
	gen.FreezeAccountOperation:     {RoleTreasuryOperator},
	gen.CloseAccountOperation:      {RoleTreasuryOperator},
	gen.GetAccountOperation:        {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer},
	gen.ListAccountsOperation:      {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer},
	gen.GetAccountBalanceOperation: {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer},
	gen.ListLedgerEntriesOperation: {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer},
}

// JWTConfig configures bearer token verification (HS256 and/or RS256).
type JWTConfig struct {
	HS256Secret []byte
	RS256PubKey *rsa.PublicKey
	ExpectedIss string
	ExpectedAud string
}

// SecurityHandler implements gen.SecurityHandler with strict fail-closed RBAC.
type SecurityHandler struct {
	cfg JWTConfig
}

var _ gen.SecurityHandler = (*SecurityHandler)(nil)

// NewSecurityHandler validates cfg and returns a SecurityHandler.
func NewSecurityHandler(cfg JWTConfig) (*SecurityHandler, error) {
	if len(cfg.HS256Secret) == 0 && cfg.RS256PubKey == nil {
		return nil, errors.New("jwt auth: at least one verification key or secret is required")
	}
	return &SecurityHandler{cfg: cfg}, nil
}

type tokenClaims struct {
	Role  string   `json:"role,omitempty"`
	Roles []string `json:"roles,omitempty"`
	jwt.RegisteredClaims
}

// HandleBearerAuth verifies the JWT signature/expiry/issuer/audience and checks
// explicit operation-to-role authorization.
func (h *SecurityHandler) HandleBearerAuth(ctx context.Context, operationName gen.OperationName, t gen.BearerAuth) (context.Context, error) {
	rawToken := strings.TrimSpace(t.Token)
	if rawToken == "" {
		return ctx, ErrUnauthenticated
	}

	var opts []jwt.ParserOption
	allowedMethods := make([]string, 0, 2)
	if len(h.cfg.HS256Secret) > 0 {
		allowedMethods = append(allowedMethods, jwt.SigningMethodHS256.Alg())
	}
	if h.cfg.RS256PubKey != nil {
		allowedMethods = append(allowedMethods, jwt.SigningMethodRS256.Alg())
	}
	opts = append(opts, jwt.WithValidMethods(allowedMethods), jwt.WithExpirationRequired())
	if h.cfg.ExpectedIss != "" {
		opts = append(opts, jwt.WithIssuer(h.cfg.ExpectedIss))
	}
	if h.cfg.ExpectedAud != "" {
		opts = append(opts, jwt.WithAudience(h.cfg.ExpectedAud))
	}

	var claims tokenClaims
	token, err := jwt.ParseWithClaims(rawToken, &claims, func(tok *jwt.Token) (any, error) {
		switch tok.Method.(type) {
		case *jwt.SigningMethodHMAC:
			if len(h.cfg.HS256Secret) == 0 {
				return nil, fmt.Errorf("hs256 disabled")
			}
			return h.cfg.HS256Secret, nil
		case *jwt.SigningMethodRSA:
			if h.cfg.RS256PubKey == nil {
				return nil, fmt.Errorf("rs256 disabled")
			}
			return h.cfg.RS256PubKey, nil
		default:
			return nil, fmt.Errorf("unexpected signing method")
		}
	}, opts...)
	if err != nil || !token.Valid || strings.TrimSpace(claims.Subject) == "" {
		return ctx, ErrUnauthenticated
	}

	roles := collectRoles(claims)
	allowed, ok := OperationAllowedRoles[operationName]
	if !ok || !hasAnyRole(roles, allowed) {
		return ctx, ErrForbidden
	}

	principal := Principal{
		Subject: strings.TrimSpace(claims.Subject),
		Roles:   roles,
	}
	return context.WithValue(ctx, claimsCtxKey{}, principal), nil
}

func collectRoles(c tokenClaims) []string {
	seen := make(map[string]struct{}, len(c.Roles)+1)
	out := make([]string, 0, len(c.Roles)+1)
	if r := strings.TrimSpace(c.Role); r != "" {
		seen[r] = struct{}{}
		out = append(out, r)
	}
	for _, r := range c.Roles {
		tr := strings.TrimSpace(r)
		if tr == "" {
			continue
		}
		if _, dup := seen[tr]; dup {
			continue
		}
		seen[tr] = struct{}{}
		out = append(out, tr)
	}
	return out
}

func hasAnyRole(have, allowed []string) bool {
	for _, h := range have {
		for _, a := range allowed {
			if h == a {
				return true
			}
		}
	}
	return false
}
