package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type HandOverConsultation struct {
	ConsultationID  string
	FromPhysicianID string
	ToPhysicianID   string
	Reason          string
	HandedOverAt    time.Time
}

func DecideHandOverConsultation(state Consultation, cmd HandOverConsultation) ([]any, error) {
	if state.Status == StatusCompleted {
		return nil, ErrConsultationAlreadyCompleted
	}
	if state.Status != StatusStarted {
		return nil, ErrConsultationNotStarted
	}

	fromPhysicianID := strings.TrimSpace(cmd.FromPhysicianID)
	toPhysicianID := strings.TrimSpace(cmd.ToPhysicianID)
	reason := strings.TrimSpace(cmd.Reason)
	if fromPhysicianID == "" ||
		toPhysicianID == "" ||
		fromPhysicianID == toPhysicianID ||
		reason == "" ||
		cmd.HandedOverAt.IsZero() {
		return nil, ErrInvalidHandover
	}

	return []any{eventsv1.ConsultationHandedOver{
		ConsultationID:  state.ConsultationID,
		FromPhysicianID: fromPhysicianID,
		ToPhysicianID:   toPhysicianID,
		Reason:          reason,
		HandedOverAt:    cmd.HandedOverAt,
	}}, nil
}
