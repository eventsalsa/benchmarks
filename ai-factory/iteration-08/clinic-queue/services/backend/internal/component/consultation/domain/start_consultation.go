package domain

import (
	"time"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// StartConsultation starts a clinical consultation for a called patient.
type StartConsultation struct {
	ConsultationID     string
	PatientID          string
	Room               string
	PatientDisplayName string
	StartedAt          time.Time
}

// DecideStartConsultation emits ConsultationStarted once per consultation stream.
func DecideStartConsultation(state ConsultationState, cmd StartConsultation) ([]v1.Event, error) {
	if state.Erased {
		return nil, ErrPatientErased
	}
	if state.Started {
		return nil, nil
	}
	return []v1.Event{
		v1.ConsultationStarted{
			ConsultationID:     cmd.ConsultationID,
			PatientID:          cmd.PatientID,
			Room:               cmd.Room,
			PatientDisplayName: cmd.PatientDisplayName,
			StartedAt:          cmd.StartedAt,
		},
	}, nil
}
