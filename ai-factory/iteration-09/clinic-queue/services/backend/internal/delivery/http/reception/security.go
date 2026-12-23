package reception

import (
	"context"

	ogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

var staffOperationRoles = map[string]shared.Role{
	ogen.RegisterPatientOperation:       shared.RoleReceptionist,
	ogen.GetPatientOperation:            shared.RoleReceptionist,
	ogen.ErasePatientOperation:          shared.RolePrivacyOfficer,
	ogen.CheckInPatientOperation:        shared.RoleReceptionist,
	ogen.CallPatientOperation:           shared.RoleReceptionist,
	ogen.CancelQueueEntryOperation:      shared.RoleReceptionist,
	ogen.MarkQueueEntryNoShowOperation:  shared.RoleReceptionist,
	ogen.ListQueueEntriesOperation:      shared.RoleReceptionist,
	ogen.IssueKioskCredentialOperation:  shared.RoleReceptionAdmin,
	ogen.GetKioskCredentialOperation:    shared.RoleReceptionAdmin,
	ogen.RotateKioskCredentialOperation: shared.RoleReceptionAdmin,
}

var nonStaffOperations = map[string]string{
	ogen.HealthOperation:       "public",
	ogen.KioskCheckInOperation: "kiosk-acl",
}

type SecurityHandler struct {
	auth *shared.StaffAuth
}

func NewSecurityHandler(tokens map[string]shared.Role) *SecurityHandler {
	return &SecurityHandler{auth: shared.NewStaffAuth(tokens, staffOperationRoles)}
}

func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, operationName ogen.OperationName, t ogen.BearerAuth) (context.Context, error) {
	if err := s.auth.Authorize(t.Token, string(operationName)); err != nil {
		return ctx, err
	}
	role, _ := s.auth.RoleForToken(t.Token)
	return shared.WithActor(ctx, string(role)), nil
}
