package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// CheckInPatientCmd represents the intent to check a patient into the waiting queue.
type CheckInPatientCmd struct {
	EntryID        uuid.UUID
	PatientID      uuid.UUID
	TicketNumber   int64
	ReasonForVisit string
	CheckedInAt    time.Time
}

// DecideCheckInPatient validates and emits PatientCheckedIn.
func DecideCheckInPatient(s QueueEntryState, cmd CheckInPatientCmd) ([]any, error) {
	if s.Status != QueueStatusNone {
		return nil, nil
	}
	if cmd.EntryID == uuid.Nil() || cmd.PatientID == uuid.Nil() || cmd.TicketNumber <= 0 {
		return nil, ErrInvalidQueueInput
	}
	return []any{
		eventsv1.PatientCheckedIn{
			EntryID:        cmd.EntryID,
			PatientID:      cmd.PatientID,
			TicketNumber:   cmd.TicketNumber,
			ReasonForVisit: strings.TrimSpace(cmd.ReasonForVisit),
			CheckedInAt:    cmd.CheckedInAt.UTC(),
		},
	}, nil
}
