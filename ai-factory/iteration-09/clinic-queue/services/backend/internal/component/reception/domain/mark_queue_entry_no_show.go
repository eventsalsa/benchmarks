package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type MarkQueueEntryNoShow struct {
	QueueEntryID string
	MarkedAt     time.Time
}

func DecideMarkQueueEntryNoShow(state QueueEntryState, cmd MarkQueueEntryNoShow) ([]any, error) {
	if state.Status == QueueStatusInitial {
		return nil, ErrQueueEntryNotFound
	}
	if state.Status != QueueStatusCalled {
		return nil, ErrQueueEntryNotCalled
	}
	return []any{eventsv1.QueueEntryMarkedNoShow{
		QueueEntryID: state.QueueEntryID,
		PatientID:    state.PatientID,
		MarkedAt:     cmd.MarkedAt,
	}}, nil
}
