package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// TicketEligibilityStreamType is the event-store stream type for TicketEligibility aggregates.
const TicketEligibilityStreamType = "TicketEligibility"

// TicketEligibility records that a clinic ticket has been called and is eligible for consultation.
type TicketEligibility struct {
	TicketID  uuid.UUID
	PatientID uuid.UUID
	QueueDate string
	CalledAt  time.Time
	Recorded  bool
}

// InitialTicketEligibility returns the initial state for a TicketEligibility stream.
func InitialTicketEligibility(id string) TicketEligibility {
	parsed, _ := uuid.Parse(id)
	return TicketEligibility{TicketID: parsed}
}

// EvolveTicketEligibility applies a consultations domain event to TicketEligibility state.
func EvolveTicketEligibility(state TicketEligibility, event any) TicketEligibility {
	switch ev := event.(type) {
	case eventsv1.CalledTicketRecorded:
		state.TicketID = ev.TicketID
		state.PatientID = ev.PatientID
		state.QueueDate = ev.QueueDate
		state.CalledAt = ev.CalledAt
		state.Recorded = true
	}
	return state
}

// RecordCalledTicket command payload.
type RecordCalledTicket struct {
	TicketID  uuid.UUID
	PatientID uuid.UUID
	QueueDate string
	CalledAt  time.Time
}

// DecideRecordCalledTicket records a called ticket. Duplicate deliveries are idempotent no-ops.
func DecideRecordCalledTicket(state TicketEligibility, cmd RecordCalledTicket) ([]any, error) {
	if cmd.TicketID == uuid.Nil() || cmd.PatientID == uuid.Nil() || cmd.QueueDate == "" {
		return nil, ErrInvalidConsultationDetails
	}
	if state.Recorded {
		return nil, nil
	}
	return []any{
		eventsv1.CalledTicketRecorded{
			TicketID:  cmd.TicketID,
			PatientID: cmd.PatientID,
			QueueDate: cmd.QueueDate,
			CalledAt:  cmd.CalledAt.UTC(),
		},
	}, nil
}
