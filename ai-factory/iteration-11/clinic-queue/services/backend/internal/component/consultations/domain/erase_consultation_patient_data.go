package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// EraseConsultationPatientDataCmd is a policy-only command scrubbing patient personal data from a consultation.
type EraseConsultationPatientDataCmd struct {
	ConsultationID uuid.UUID
	ErasedAt       time.Time
}

// DecideEraseConsultationPatientData validates and emits ConsultationPatientDataErased (idempotent).
func DecideEraseConsultationPatientData(s ConsultationState, cmd EraseConsultationPatientDataCmd) ([]any, error) {
	if s.Status == ConsultationStatusNone {
		return nil, ErrConsultationNotFound
	}
	if s.PatientDataErased {
		return nil, nil
	}
	return []any{
		eventsv1.ConsultationPatientDataErased{
			ConsultationID: s.ConsultationID,
			PatientID:      s.PatientID,
			ErasedAt:       cmd.ErasedAt.UTC(),
		},
	}, nil
}
