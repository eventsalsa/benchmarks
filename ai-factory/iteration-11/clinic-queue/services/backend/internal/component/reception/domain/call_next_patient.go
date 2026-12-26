package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// CallNextPatientCmd represents the intent to call a waiting patient into a room.
type CallNextPatientCmd struct {
	EntryID  uuid.UUID
	Room     string
	CalledAt time.Time
}

// DecideCallNextPatient validates and emits PatientCalled.
func DecideCallNextPatient(s QueueEntryState, cmd CallNextPatientCmd) ([]any, error) {
	if s.Status == QueueStatusNone {
		return nil, ErrQueueEntryNotFound
	}
	if s.Status != QueueStatusWaiting {
		return nil, ErrQueueEntryNotWaiting
	}
	room := strings.TrimSpace(cmd.Room)
	if room == "" {
		return nil, ErrInvalidQueueInput
	}
	return []any{
		eventsv1.PatientCalled{
			EntryID:   s.EntryID,
			PatientID: s.PatientID,
			Room:      room,
			CalledAt:  cmd.CalledAt.UTC(),
		},
	}, nil
}
