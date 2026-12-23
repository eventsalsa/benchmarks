package consultation

import (
	"context"

	ogen "clinicqueue.dev/backend/internal/delivery/http/consultation/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

var staffOperationRoles = map[string]shared.Role{
	ogen.RecordConsultationOperation:       shared.RoleClinician,
	ogen.GetConsultationOperation:          shared.RoleClinician,
	ogen.ListPatientConsultationsOperation: shared.RoleClinician,
	ogen.GetConsultationPatientOperation:   shared.RoleClinician,
	ogen.ScheduleFollowUpOperation:         shared.RoleClinician,
	ogen.GetFollowUpOperation:              shared.RoleClinician,
	ogen.ListPatientFollowUpsOperation:     shared.RoleClinician,
}

var nonStaffOperations = map[string]string{
	ogen.HealthOperation: "public",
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
