package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// StartConsultationCmd represents a clinician starting a prepared consultation.
type StartConsultationCmd struct {
	ConsultationID uuid.UUID
	ClinicianID    string
	StartedAt      time.Time
}

// DecideStartConsultation validates and emits ConsultationStarted.
func DecideStartConsultation(s ConsultationState, cmd StartConsultationCmd) ([]any, error) {
	if s.Status == ConsultationStatusNone {
		return nil, ErrConsultationNotFound
	}
	if s.Status != ConsultationStatusPrepared {
		return nil, ErrConsultationNotPrepared
	}
	clinicianID := strings.TrimSpace(cmd.ClinicianID)
	if clinicianID == "" {
		return nil, ErrInvalidConsultationInput
	}
	return []any{
		eventsv1.ConsultationStarted{
			ConsultationID: s.ConsultationID,
			ClinicianID:    clinicianID,
			StartedAt:      cmd.StartedAt.UTC(),
		},
	}, nil
}
