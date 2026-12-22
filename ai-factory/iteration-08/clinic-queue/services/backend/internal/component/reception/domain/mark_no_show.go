package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// MarkNoShow records that a checked-in patient did not attend.
type MarkNoShow struct {
	QueueEntryID string
	MarkedAt     time.Time
}

// DecideMarkNoShow emits PatientMarkedNoShow once per active queue entry.
func DecideMarkNoShow(state QueueEntryState, cmd MarkNoShow) ([]v1.Event, error) {
	if state.NoShow {
		return nil, nil
	}
	if !state.CheckedIn {
		return nil, ErrQueueEntryNotFound
	}
	if state.Cancelled {
		return nil, ErrQueueEntryNotActive
	}
	return []v1.Event{
		v1.PatientMarkedNoShow{QueueEntryID: state.QueueEntryID, MarkedAt: cmd.MarkedAt},
	}, nil
}
