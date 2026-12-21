package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type CompleteConsultation struct {
	ConsultationID string
	Outcome        string
	CompletedAt    string
}

func DecideCompleteConsultation(state Consultation, cmd CompleteConsultation) ([]v1.Event, error) {
	if !state.Opened {
		return nil, ErrUnknownConsultation
	}
	if state.Redacted {
		return nil, ErrConsultationRedacted
	}
	if state.Completed {
		return nil, nil
	}
	outcome := strings.TrimSpace(cmd.Outcome)
	if outcome == "" {
		return nil, ErrInvalidOutcome
	}
	return []v1.Event{
		v1.ConsultationCompleted{
			ConsultationID: state.ConsultationID,
			PatientID:      state.PatientID,
			Outcome:        outcome,
			CompletedAt:    cmd.CompletedAt,
		},
	}, nil
}
