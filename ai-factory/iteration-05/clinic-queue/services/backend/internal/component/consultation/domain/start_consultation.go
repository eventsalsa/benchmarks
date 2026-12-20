package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type StartConsultation struct {
	ConsultationID string
	TicketID       string
	PatientID      string
	Priority       string
	StartedAt      time.Time
}

func validateStartCommand(cmd StartConsultation) (StartConsultation, error) {
	cmd.ConsultationID = strings.TrimSpace(cmd.ConsultationID)
	cmd.TicketID = strings.TrimSpace(cmd.TicketID)
	cmd.PatientID = strings.TrimSpace(cmd.PatientID)

	if cmd.ConsultationID == "" ||
		cmd.TicketID == "" ||
		cmd.PatientID == "" ||
		!validPriority(cmd.Priority) ||
		cmd.StartedAt.IsZero() {
		return StartConsultation{}, ErrInvalidStart
	}
	return cmd, nil
}

func DecideStartConsultation(state Consultation, cmd StartConsultation) ([]any, error) {
	validated, err := validateStartCommand(cmd)
	if err != nil {
		return nil, err
	}

	if state.Status == StatusStarted || state.Status == StatusCompleted {
		return nil, nil
	}

	return []any{eventsv1.ConsultationStarted{
		ConsultationID: validated.ConsultationID,
		TicketID:       validated.TicketID,
		PatientID:      validated.PatientID,
		Priority:       validated.Priority,
		StartedAt:      validated.StartedAt,
	}}, nil
}
