package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/ogen-go/ogen/ogenerrors"

	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

// OperationRoles defines explicit fail-closed operation-to-role authorization for every ogen operation.
var OperationRoles = map[openapi.OperationName][]string{
	openapi.RegisterPatientOperation:            {auth.RoleReceptionist},
	openapi.GetPatientOperation:                 {auth.RoleReceptionist, auth.RolePrivacyOfficer},
	openapi.ErasePatientOperation:               {auth.RolePrivacyOfficer},
	openapi.IssueKioskCredentialOperation:       {auth.RoleReceptionist},
	openapi.ListKioskCredentialsOperation:       {auth.RoleReceptionist, auth.RolePrivacyOfficer},
	openapi.VerifyKioskCredentialOperation:      {auth.RoleKiosk},
	openapi.RevokeKioskCredentialOperation:      {auth.RoleReceptionist},
	openapi.CheckInPatientOperation:             {auth.RoleReceptionist, auth.RoleKiosk},
	openapi.EscalateQueueEntryPriorityOperation: {auth.RoleReceptionist, auth.RoleClinician},
	openapi.ListQueueBoardOperation:             {auth.RoleReceptionist, auth.RoleClinician, auth.RoleKiosk, auth.RolePrivacyOfficer},
	openapi.GetQueueEntryOperation:              {auth.RoleReceptionist, auth.RoleClinician, auth.RoleKiosk, auth.RolePrivacyOfficer},
	openapi.CallNextPatientOperation:            {auth.RoleReceptionist, auth.RoleClinician},
	openapi.CancelQueueEntryOperation:           {auth.RoleReceptionist, auth.RoleKiosk},
	openapi.RecordNoShowOperation:               {auth.RoleReceptionist, auth.RoleClinician},
	openapi.GetPatientProfileOperation:          {auth.RoleClinician, auth.RolePrivacyOfficer},
	openapi.ListConsultationsOperation:          {auth.RoleClinician, auth.RolePrivacyOfficer},
	openapi.GetConsultationOperation:            {auth.RoleClinician, auth.RolePrivacyOfficer},
	openapi.StartConsultationOperation:          {auth.RoleClinician},
	openapi.RecordConsultationNotesOperation:    {auth.RoleClinician},
	openapi.CompleteConsultationOperation:       {auth.RoleClinician},
}

// SecurityHandler enforces Ed25519 JWT authentication and explicit operation-to-role authorization.
type SecurityHandler struct {
	verifier *auth.Verifier
}

var _ openapi.SecurityHandler = (*SecurityHandler)(nil)

// NewSecurityHandler constructs SecurityHandler backed by verifier.
func NewSecurityHandler(verifier *auth.Verifier) *SecurityHandler {
	return &SecurityHandler{verifier: verifier}
}

// HandleBearerAuth verifies the Ed25519 JWT and checks operationName against OperationRoles.
func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, operationName openapi.OperationName, t openapi.BearerAuth) (context.Context, error) {
	if s.verifier == nil {
		return nil, auth.ErrUnauthenticated
	}
	principal, err := s.verifier.Verify(t.GetToken())
	if err != nil {
		return nil, auth.ErrUnauthenticated
	}
	allowedRoles, ok := OperationRoles[operationName]
	if !ok || !slices.Contains(allowedRoles, principal.Role) {
		return nil, auth.ErrForbidden
	}
	return auth.WithPrincipal(ctx, principal), nil
}

// ErrorHandler writes uniform, opaque JSON error responses while keeping 401 and 403 distinct.
func ErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	w.Header().Set("Content-Type", "application/json")

	var (
		status int
		code   string
		msg    string
	)

	var secErr *ogenerrors.SecurityError
	switch {
	case errors.Is(err, auth.ErrForbidden):
		status = http.StatusForbidden
		code = "forbidden"
		msg = "access denied"
	case errors.Is(err, auth.ErrUnauthenticated), errors.As(err, &secErr):
		status = http.StatusUnauthorized
		code = "unauthorized"
		msg = "authentication required"
	case errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
		status = http.StatusUnauthorized
		code = "unauthorized"
		msg = "authentication required"
	default:
		var reqErr *ogenerrors.DecodeParamsError
		var bodyErr *ogenerrors.DecodeBodyError
		var reqBodyErr *ogenerrors.DecodeRequestError
		if errors.As(err, &reqErr) || errors.As(err, &bodyErr) || errors.As(err, &reqBodyErr) {
			status = http.StatusBadRequest
			code = "bad_request"
			msg = "invalid request"
		} else {
			status = http.StatusBadRequest
			code = "bad_request"
			msg = "request rejected"
		}
	}

	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(openapi.ErrorResponse{
		Error:   code,
		Message: msg,
	})
}
