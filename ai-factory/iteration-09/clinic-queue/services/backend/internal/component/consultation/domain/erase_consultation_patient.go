package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

type EraseConsultationPatient struct {
	PatientID string
	ErasedAt  time.Time
}

func DecideEraseConsultationPatient(state ConsultationPatientState, cmd EraseConsultationPatient) ([]any, error) {
	patientID := strings.TrimSpace(cmd.PatientID)
	if patientID == "" {
		return nil, ErrInvalidConsultationPatient
	}
	if state.Status == ConsultationPatientStatusErased {
		return nil, nil
	}
	return []any{eventsv1.ConsultationPatientErased{
		PatientID: patientID,
		ErasedAt:  cmd.ErasedAt,
	}}, nil
}
