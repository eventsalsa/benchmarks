package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type CancelQueueEntry struct {
	QueueEntryID string
	CancelledAt  time.Time
}

func DecideCancelQueueEntry(state QueueEntryState, cmd CancelQueueEntry) ([]any, error) {
	if state.Status == QueueStatusInitial {
		return nil, ErrQueueEntryNotFound
	}
	if state.Status.Terminal() {
		return nil, ErrQueueEntryTerminal
	}
	return []any{eventsv1.QueueEntryCancelled{
		QueueEntryID: state.QueueEntryID,
		PatientID:    state.PatientID,
		CancelledAt:  cmd.CancelledAt,
	}}, nil
}
