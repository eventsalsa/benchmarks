package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// CompleteConsultationCmd represents completing an in-progress consultation with an outcome.
type CompleteConsultationCmd struct {
	ConsultationID uuid.UUID
	Outcome        string
	CompletedAt    time.Time
}

// DecideCompleteConsultation validates and emits ConsultationCompleted.
func DecideCompleteConsultation(s ConsultationState, cmd CompleteConsultationCmd) ([]any, error) {
	if s.Status == ConsultationStatusNone {
		return nil, ErrConsultationNotFound
	}
	if s.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotInProgress
	}
	outcome := strings.TrimSpace(cmd.Outcome)
	if outcome == "" {
		outcome = s.Outcome
	}
	if outcome == "" {
		return nil, ErrOutcomeRequired
	}
	return []any{
		eventsv1.ConsultationCompleted{
			ConsultationID: s.ConsultationID,
			EntryID:        s.EntryID,
			PatientID:      s.PatientID,
			Outcome:        outcome,
			CompletedAt:    cmd.CompletedAt.UTC(),
		},
	}, nil
}
