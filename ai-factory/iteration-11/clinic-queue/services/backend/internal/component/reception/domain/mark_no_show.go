package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// MarkNoShowCmd represents the intent to mark a called patient as no-show.
type MarkNoShowCmd struct {
	EntryID  uuid.UUID
	MarkedAt time.Time
}

// DecideMarkNoShow validates and emits QueueEntryMarkedNoShow.
func DecideMarkNoShow(s QueueEntryState, cmd MarkNoShowCmd) ([]any, error) {
	if s.Status == QueueStatusNone {
		return nil, ErrQueueEntryNotFound
	}
	if s.Status != QueueStatusCalled {
		return nil, ErrQueueEntryNotCalled
	}
	return []any{
		eventsv1.QueueEntryMarkedNoShow{
			EntryID:   s.EntryID,
			PatientID: s.PatientID,
			MarkedAt:  cmd.MarkedAt.UTC(),
		},
	}, nil
}
