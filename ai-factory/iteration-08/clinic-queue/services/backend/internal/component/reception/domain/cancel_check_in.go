package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// CancelCheckIn removes an active checked-in patient from the queue.
type CancelCheckIn struct {
	QueueEntryID string
	CancelledAt  time.Time
}

// DecideCancelCheckIn emits CheckInCancelled once per active queue entry.
func DecideCancelCheckIn(state QueueEntryState, cmd CancelCheckIn) ([]v1.Event, error) {
	if state.Cancelled {
		return nil, nil
	}
	if !state.CheckedIn {
		return nil, ErrQueueEntryNotFound
	}
	if state.NoShow {
		return nil, ErrQueueEntryNotActive
	}
	return []v1.Event{
		v1.CheckInCancelled{QueueEntryID: state.QueueEntryID, CancelledAt: cmd.CancelledAt},
	}, nil
}
