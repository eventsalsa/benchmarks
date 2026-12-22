package domain

import (
	"time"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// CompleteConsultation marks an active consultation as finished.
type CompleteConsultation struct {
	ConsultationID string
	CompletedAt    time.Time
}

// DecideCompleteConsultation emits ConsultationCompleted once and no-ops when already completed.
func DecideCompleteConsultation(state ConsultationState, cmd CompleteConsultation) ([]v1.Event, error) {
	if !state.Started {
		return nil, ErrConsultationNotFound
	}
	if state.Erased {
		return nil, ErrPatientErased
	}
	if state.Completed {
		return nil, nil
	}
	return []v1.Event{
		v1.ConsultationCompleted{ConsultationID: state.ConsultationID, CompletedAt: cmd.CompletedAt},
	}, nil
}
