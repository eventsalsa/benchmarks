// Package delivery implements contract-first OpenAPI + ogen REST handlers delegating
// exclusively to command.Bus and query.Bus with fail-closed JWT RBAC.
package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

var (
	// ErrUnauthenticated indicates missing, malformed, expired, or invalid bearer token.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrForbidden indicates a valid token whose role is not permitted for the target operation.
	ErrForbidden = errors.New("forbidden")
)

// OperationRoles explicitly maps every generated OpenAPI operation to its allowed actor roles.
// Deny-by-default: any operation absent from this map fails closed with ErrForbidden.
var OperationRoles = map[oas.OperationName][]auth.Role{
	// Reception: patient & privacy
	oas.RegisterPatientOperation:      {auth.RoleReceptionist},
	oas.GetPatientSummaryOperation:    {auth.RoleReceptionist, auth.RolePrivacyOfficer},
	oas.ListPatientSummariesOperation: {auth.RoleReceptionist, auth.RolePrivacyOfficer},
	oas.ErasePatientDataOperation:     {auth.RolePrivacyOfficer},

	// Reception: queue lifecycle
	oas.CheckInPatientOperation:             {auth.RoleReceptionist, auth.RoleKiosk},
	oas.EscalateQueueEntryPriorityOperation: {auth.RoleReceptionist, auth.RoleClinician},
	oas.ListQueueBoardOperation:             {auth.RoleReceptionist, auth.RoleClinician, auth.RoleKiosk},
	oas.CallNextPatientOperation:            {auth.RoleClinician},
	oas.CancelQueueEntryOperation:           {auth.RoleReceptionist},
	oas.MarkQueueEntryNoShowOperation:       {auth.RoleReceptionist},

	// Reception: kiosk credentials
	oas.IssueKioskCredentialOperation:  {auth.RoleReceptionist},
	oas.ListKioskCredentialsOperation:  {auth.RoleReceptionist},
	oas.VerifyKioskCredentialOperation: {auth.RoleKiosk},

	// Consultations
	oas.GetConsultationSummaryOperation:    {auth.RoleClinician, auth.RolePrivacyOfficer},
	oas.ListConsultationSummariesOperation: {auth.RoleClinician, auth.RolePrivacyOfficer},
	oas.StartConsultationOperation:         {auth.RoleClinician},
	oas.RecordConsultationNoteOperation:    {auth.RoleClinician},
	oas.ListConsultationNotesOperation:     {auth.RoleClinician, auth.RolePrivacyOfficer},
	oas.RecordConsultationOutcomeOperation: {auth.RoleClinician},
	oas.CompleteConsultationOperation:      {auth.RoleClinician},
}

type jwtClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// SecurityHandler authenticates HS256 bearer JWTs and enforces explicit operation-to-role RBAC.
type SecurityHandler struct {
	signingKey []byte
	issuer     string
	audience   string
}

var _ oas.SecurityHandler = (*SecurityHandler)(nil)

// NewSecurityHandler constructs a fail-closed SecurityHandler.
func NewSecurityHandler(signingKey []byte, issuer, audience string) (*SecurityHandler, error) {
	if len(signingKey) < 32 {
		return nil, errors.New("jwt signing key must be at least 32 bytes")
	}
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(audience) == "" {
		return nil, errors.New("jwt issuer and audience must not be empty")
	}
	cp := make([]byte, len(signingKey))
	copy(cp, signingKey)
	return &SecurityHandler{
		signingKey: cp,
		issuer:     issuer,
		audience:   audience,
	}, nil
}

// HandleBearerAuth validates the JWT signature, issuer, audience, expiry, and operation RBAC.
func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, op oas.OperationName, t oas.BearerAuth) (context.Context, error) {
	raw := strings.TrimSpace(t.Token)
	if raw == "" {
		return ctx, ErrUnauthenticated
	}

	var claims jwtClaims
	tok, err := jwt.ParseWithClaims(
		raw,
		&claims,
		func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok || token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return s.signingKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(s.issuer),
		jwt.WithAudience(s.audience),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !tok.Valid || strings.TrimSpace(claims.Subject) == "" {
		return ctx, ErrUnauthenticated
	}

	role := auth.Role(strings.TrimSpace(claims.Role))
	if !isAllowed(op, role) {
		return ctx, ErrForbidden
	}

	return auth.WithPrincipal(ctx, auth.Principal{
		Subject: strings.TrimSpace(claims.Subject),
		Role:    role,
	}), nil
}

func isAllowed(op oas.OperationName, role auth.Role) bool {
	allowed, ok := OperationRoles[op]
	if !ok {
		return false
	}
	for _, candidate := range allowed {
		if candidate == role {
			return true
		}
	}
	return false
}
