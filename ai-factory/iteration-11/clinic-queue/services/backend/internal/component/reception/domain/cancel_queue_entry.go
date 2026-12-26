package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// CancelQueueEntryCmd represents the intent to cancel a waiting or called queue entry.
type CancelQueueEntryCmd struct {
	EntryID     uuid.UUID
	Reason      string
	CancelledAt time.Time
}

// DecideCancelQueueEntry validates and emits QueueEntryCancelled.
func DecideCancelQueueEntry(s QueueEntryState, cmd CancelQueueEntryCmd) ([]any, error) {
	if s.Status == QueueStatusNone {
		return nil, ErrQueueEntryNotFound
	}
	if s.Status != QueueStatusWaiting && s.Status != QueueStatusCalled {
		return nil, ErrQueueEntryNotCancelable
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		return nil, ErrInvalidQueueInput
	}
	return []any{
		eventsv1.QueueEntryCancelled{
			EntryID:     s.EntryID,
			PatientID:   s.PatientID,
			Reason:      reason,
			CancelledAt: cmd.CancelledAt.UTC(),
		},
	}, nil
}
