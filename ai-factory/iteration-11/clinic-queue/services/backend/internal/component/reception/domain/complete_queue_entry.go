package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// CompleteQueueEntryCmd is a policy-only command triggered when a consultation completes.
type CompleteQueueEntryCmd struct {
	EntryID     uuid.UUID
	CompletedAt time.Time
}

// DecideCompleteQueueEntry validates and emits QueueEntryCompleted (idempotent if already completed).
func DecideCompleteQueueEntry(s QueueEntryState, cmd CompleteQueueEntryCmd) ([]any, error) {
	if s.Status == QueueStatusNone {
		return nil, ErrQueueEntryNotFound
	}
	if s.Status == QueueStatusCompleted {
		return nil, nil
	}
	if s.Status != QueueStatusCalled {
		return nil, ErrQueueEntryNotCalled
	}
	return []any{
		eventsv1.QueueEntryCompleted{
			EntryID:     s.EntryID,
			PatientID:   s.PatientID,
			CompletedAt: cmd.CompletedAt.UTC(),
		},
	}, nil
}
