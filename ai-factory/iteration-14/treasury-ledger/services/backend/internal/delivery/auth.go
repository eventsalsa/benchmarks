package delivery

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	ht "github.com/ogen-go/ogen/http"
	"github.com/ogen-go/ogen/ogenerrors"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
)

// Role constants matching specs/infra.md.
const (
	RoleTreasuryOperator  = "treasury_operator"
	RoleTreasuryApprover  = "treasury_approver"
	RoleFinanceViewer     = "finance_viewer"
	RoleTreasuryViewer    = "treasury_viewer"
	RoleComplianceOfficer = "compliance_officer"
)

var (
	errUnauthorized = errors.New("unauthorized")
	errForbidden    = errors.New("forbidden")
)

type actorContextKey struct{}

// Actor holds verified caller identity extracted from the Ed25519 bearer JWT.
type Actor struct {
	Subject string
	Roles   []string
}

// ActorFromContext retrieves the authenticated Actor from ctx.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorContextKey{}).(Actor)
	return a, ok
}

// OperationRoles maps every generated ogen operation explicitly to its permitted roles.
var OperationRoles = map[openapi.OperationName][]string{
	openapi.InitiateTransferOperation:         {RoleTreasuryOperator},
	openapi.ApproveTransferOperation:          {RoleTreasuryApprover},
	openapi.RejectTransferOperation:           {RoleTreasuryApprover},
	openapi.ReverseTransferOperation:          {RoleTreasuryApprover},
	openapi.ListTransfersOperation:            {RoleTreasuryOperator, RoleTreasuryApprover, RoleTreasuryViewer},
	openapi.GetTransferOperation:              {RoleTreasuryOperator, RoleTreasuryApprover, RoleTreasuryViewer, RoleComplianceOfficer},
	openapi.CancelTransferOperation:           {RoleTreasuryOperator},
	openapi.EraseTransferBankDetailsOperation: {RoleComplianceOfficer},
	openapi.OpenAccountOperation:              {RoleTreasuryOperator},
	openapi.ListAccountsOperation:             {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer, RoleTreasuryViewer},
	openapi.GetAccountOperation:               {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer, RoleTreasuryViewer},
	openapi.CloseAccountOperation:             {RoleTreasuryOperator},
	openapi.PostJournalEntryOperation:         {RoleTreasuryOperator},
	openapi.ListLedgerEntriesOperation:        {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer, RoleTreasuryViewer},
	openapi.GetLedgerEntryOperation:           {RoleTreasuryOperator, RoleTreasuryApprover, RoleFinanceViewer, RoleTreasuryViewer},
}

type jwtClaims struct {
	Roles []string `json:"roles"`
	jwt.RegisteredClaims
}

// JWTSecurityHandler verifies Ed25519 bearer JWTs and enforces OperationRoles.
type JWTSecurityHandler struct {
	pubKey ed25519.PublicKey
}

var _ openapi.SecurityHandler = (*JWTSecurityHandler)(nil)

// NewJWTSecurityHandler constructs a fail-closed Ed25519 JWT security handler.
func NewJWTSecurityHandler(pubKey ed25519.PublicKey) (*JWTSecurityHandler, error) {
	if len(pubKey) != ed25519.PublicKeySize {
		return nil, errors.New("delivery auth: valid Ed25519 public key is required")
	}
	return &JWTSecurityHandler{pubKey: pubKey}, nil
}

// HandleBearerAuth verifies the JWT signature and checks operation-level RBAC.
func (s *JWTSecurityHandler) HandleBearerAuth(ctx context.Context, operationName openapi.OperationName, t openapi.BearerAuth) (context.Context, error) {
	rawToken := strings.TrimSpace(t.Token)
	if rawToken == "" {
		return nil, errUnauthorized
	}

	var claims jwtClaims
	tok, err := jwt.ParseWithClaims(rawToken, &claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodEdDSA {
			return nil, errUnauthorized
		}
		return s.pubKey, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}))
	if err != nil || !tok.Valid {
		return nil, errUnauthorized
	}

	subject := strings.TrimSpace(claims.Subject)
	if subject == "" {
		return nil, errUnauthorized
	}

	allowed, ok := OperationRoles[operationName]
	if !ok || len(allowed) == 0 {
		// Fail closed on any unmapped operation.
		return nil, errForbidden
	}
	authorized := false
	for _, role := range claims.Roles {
		if slices.Contains(allowed, role) {
			authorized = true
			break
		}
	}
	if !authorized {
		return nil, errForbidden
	}

	return context.WithValue(ctx, actorContextKey{}, Actor{
		Subject: subject,
		Roles:   slices.Clone(claims.Roles),
	}), nil
}

// OpaqueErrorHandler writes uniform non-disclosing JSON error responses for ogen edge errors,
// preserving 401 (unauthenticated) vs 403 (unauthorized).
func OpaqueErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	msg := "internal server error"

	// Check SecurityError first so 401 and 403 stay strictly distinct.
	var secErr *ogenerrors.SecurityError
	if errors.As(err, &secErr) {
		if errors.Is(secErr.Err, errForbidden) {
			writeJSONError(w, http.StatusForbidden, "forbidden", "forbidden")
			return
		}
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	switch {
	case errors.Is(err, errForbidden):
		status = http.StatusForbidden
		code = "forbidden"
		msg = "forbidden"
	case errors.Is(err, errUnauthorized),
		errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied),
		errors.Is(err, ht.ErrNotImplemented):
		status = http.StatusUnauthorized
		code = "unauthorized"
		msg = "unauthorized"
	default:
		if ogenerrors.ErrorCode(err) >= 400 && ogenerrors.ErrorCode(err) < 500 {
			status = http.StatusBadRequest
			code = "invalid_request"
			msg = "invalid request"
		}
	}

	writeJSONError(w, status, code, msg)
}

func writeJSONError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(openapi.ErrorResponse{
		Code:    code,
		Message: msg,
	})
}
