package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/example/clinic-queue/services/backend/internal/delivery/http/oas"
)

// Role identifies the authenticated caller role.
type Role string

const (
	RoleReceptionist Role = "Receptionist"
	RoleClinician    Role = "Clinician"
	RoleKiosk        Role = "Kiosk"
)

var (
	errUnauthenticated = errors.New("unauthenticated")
	errForbidden       = errors.New("forbidden")
)

type roleContextKey struct{}

// RoleFromContext returns the authenticated caller role, if present.
func RoleFromContext(ctx context.Context) (Role, bool) {
	r, ok := ctx.Value(roleContextKey{}).(Role)
	return r, ok
}

// AuthTokens holds bearer credentials loaded from environment variables.
type AuthTokens struct {
	ReceptionistToken string
	ClinicianToken    string
	KioskToken        string
}

// SecurityHandler enforces fail-closed authentication and per-operation RBAC.
type SecurityHandler struct {
	tokens AuthTokens
}

// NewSecurityHandler constructs a SecurityHandler.
func NewSecurityHandler(tokens AuthTokens) *SecurityHandler {
	return &SecurityHandler{tokens: tokens}
}

// allowedRoles maps every protected ogen OperationName to its allowed roles.
// Any operation absent from this map fails closed with 403 Forbidden.
var allowedRoles = map[oas.OperationName][]Role{
	oas.RegisterPatientOperation:            {RoleReceptionist},
	oas.GetPatientOperation:                 {RoleReceptionist},
	oas.ErasePatientPersonalDataOperation:   {RoleReceptionist},
	oas.CheckInPatientOperation:             {RoleReceptionist},
	oas.CallNextPatientOperation:            {RoleReceptionist},
	oas.CancelTicketOperation:               {RoleReceptionist},
	oas.RecordNoShowOperation:               {RoleReceptionist},
	oas.IssueKioskCredentialOperation:       {RoleReceptionist},
	oas.GetKioskCredentialOperation:         {RoleReceptionist},
	oas.RevokeKioskCredentialOperation:      {RoleReceptionist},
	oas.GetQueueBoardOperation:              {RoleReceptionist, RoleClinician},
	oas.GetClinicianQueueOperation:          {RoleClinician},
	oas.VerifyKioskCredentialOperation:      {RoleKiosk},
	oas.StartConsultationOperation:          {RoleClinician},
	oas.GetConsultationOperation:            {RoleClinician},
	oas.RecordConsultationNotesOperation:    {RoleClinician},
	oas.RecordConsultationOutcomeOperation:  {RoleClinician},
	oas.CompleteConsultationOperation:       {RoleClinician},
	oas.ListConsultationsByPatientOperation: {RoleClinician},
}

// HandleBearerAuth validates the bearer token in constant time and enforces role authorization.
func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, op oas.OperationName, t oas.BearerAuth) (context.Context, error) {
	role, ok := s.resolveRole(t.GetToken())
	if !ok {
		return ctx, errUnauthenticated
	}
	permitted, exists := allowedRoles[op]
	if !exists {
		return ctx, errForbidden
	}
	for _, r := range permitted {
		if r == role {
			return context.WithValue(ctx, roleContextKey{}, role), nil
		}
	}
	return ctx, errForbidden
}

func (s *SecurityHandler) resolveRole(token string) (Role, bool) {
	if token == "" {
		return "", false
	}
	if s.tokens.ReceptionistToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.tokens.ReceptionistToken)) == 1 {
		return RoleReceptionist, true
	}
	if s.tokens.ClinicianToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.tokens.ClinicianToken)) == 1 {
		return RoleClinician, true
	}
	if s.tokens.KioskToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.tokens.KioskToken)) == 1 {
		return RoleKiosk, true
	}
	return "", false
}
