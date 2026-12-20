package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type CompleteConsultation struct {
	ConsultationID string
	PhysicianID    string
	Disposition    string
	CompletedAt    time.Time
}

func DecideCompleteConsultation(state Consultation, cmd CompleteConsultation) ([]any, error) {
	if state.Status == StatusCompleted {
		return nil, ErrConsultationAlreadyCompleted
	}
	if state.Status != StatusStarted {
		return nil, ErrConsultationNotStarted
	}

	physicianID := strings.TrimSpace(cmd.PhysicianID)
	if physicianID == "" || !validDisposition(cmd.Disposition) || cmd.CompletedAt.IsZero() {
		return nil, ErrInvalidCompletion
	}

	return []any{eventsv1.ConsultationCompleted{
		ConsultationID: state.ConsultationID,
		PhysicianID:    physicianID,
		Disposition:    cmd.Disposition,
		CompletedAt:    cmd.CompletedAt,
	}}, nil
}
