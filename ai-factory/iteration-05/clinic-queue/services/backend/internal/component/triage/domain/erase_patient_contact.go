package domain

import (
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain/events/v1"
)

type ErasePatientContact struct {
	TicketID string
	ErasedAt time.Time
}

func DecideErasePatientContact(state TriageTicket, cmd ErasePatientContact) ([]any, error) {
	if state.Status != StatusCheckedIn && state.Status != StatusTriaged {
		return nil, ErrTicketNotCheckedIn
	}
	if cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidErasure
	}
	if state.ContactErased {
		return nil, nil
	}

	return []any{eventsv1.PatientContactErased{
		TicketID:  state.TicketID,
		PatientID: state.PatientID,
		ErasedAt:  cmd.ErasedAt,
	}}, nil
}
