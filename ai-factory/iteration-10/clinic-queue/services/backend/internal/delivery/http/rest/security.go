package rest

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"eventsalsa.dev/cqrs/query"

	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

// Role identifies an authenticated caller's role at the HTTP edge.
type Role string

const (
	RoleReceptionStaff Role = "reception_staff"
	RolePrivacyOfficer Role = "privacy_officer"
	RoleClinician      Role = "clinician"
	RoleKiosk          Role = "kiosk"
)

type roleCtxKey struct{}

// AuthConfig configures static staff/officer/clinician bearer tokens.
type AuthConfig struct {
	ReceptionStaffToken string
	PrivacyOfficerToken string
	ClinicianToken      string
}

var (
	errUnauthorized = errors.New("unauthorized")
	errForbidden    = errors.New("forbidden")
)

// SecurityHandler authenticates Bearer tokens and verifies fail-closed operation-to-role rules.
type SecurityHandler struct {
	cfg      AuthConfig
	queryBus *query.Bus
}

func NewSecurityHandler(cfg AuthConfig, queryBus *query.Bus) *SecurityHandler {
	return &SecurityHandler{cfg: cfg, queryBus: queryBus}
}

var operationRoles = map[string][]Role{
	gen.RegisterPatientOperation:       {RoleReceptionStaff},
	gen.GetPatientOperation:            {RoleReceptionStaff},
	gen.ErasePatientOperation:          {RolePrivacyOfficer},
	gen.CheckInPatientOperation:        {RoleReceptionStaff, RoleKiosk},
	gen.ListQueueOperation:             {RoleReceptionStaff},
	gen.GetQueueEntryOperation:         {RoleReceptionStaff},
	gen.CallPatientOperation:           {RoleReceptionStaff},
	gen.CancelQueueEntryOperation:      {RoleReceptionStaff},
	gen.MarkNoShowOperation:            {RoleReceptionStaff},
	gen.IssueKioskCredentialOperation:  {RoleReceptionStaff},
	gen.GetKioskCredentialOperation:    {RoleReceptionStaff},
	gen.RotateKioskCredentialOperation: {RoleReceptionStaff},
	gen.RevokeKioskCredentialOperation: {RoleReceptionStaff},
	gen.ListConsultationsOperation:     {RoleClinician},
	gen.GetConsultationOperation:       {RoleClinician},
	gen.RecordConsultationOperation:    {RoleClinician},
	gen.ScheduleFollowUpOperation:      {RoleReceptionStaff},
	gen.ListFollowUpsOperation:         {RoleReceptionStaff},
	gen.GetFollowUpOperation:           {RoleReceptionStaff},
	gen.CancelFollowUpOperation:        {RoleReceptionStaff},
}

func constantTimeEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// HandleBearerAuth authenticates the bearer token and enforces per-operation authorization.
func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, operationName gen.OperationName, t gen.BearerAuth) (context.Context, error) {
	token := t.Token
	if token == "" || strings.TrimSpace(token) != token {
		return nil, errUnauthorized
	}

	var callerRole Role
	switch {
	case constantTimeEqual(token, s.cfg.ReceptionStaffToken):
		callerRole = RoleReceptionStaff
	case constantTimeEqual(token, s.cfg.PrivacyOfficerToken):
		callerRole = RolePrivacyOfficer
	case constantTimeEqual(token, s.cfg.ClinicianToken):
		callerRole = RoleClinician
	default:
		ok, err := query.Execute[bool](ctx, s.queryBus, receptionQueries.VerifyKioskTokenV1{Secret: token})
		if err != nil || !ok {
			return nil, errUnauthorized
		}
		callerRole = RoleKiosk
	}

	allowed, exists := operationRoles[string(operationName)]
	if !exists {
		return nil, errForbidden
	}
	for _, r := range allowed {
		if r == callerRole {
			return context.WithValue(ctx, roleCtxKey{}, callerRole), nil
		}
	}
	return nil, errForbidden
}

// OgenErrorHandler maps security and decode errors cleanly without disclosing internals.
func OgenErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	mapped := mapError(err)
	writeJSONError(w, mapped.StatusCode, mapped.Response.Code, mapped.Response.Message)
}

// NotFoundHandler returns a uniform JSON 404 response.
func NotFoundHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSONError(w, http.StatusNotFound, "not_found", "resource not found")
}

// MethodNotAllowedHandler returns a uniform JSON 405 response.
func MethodNotAllowedHandler(w http.ResponseWriter, _ *http.Request, _ string) {
	writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}
