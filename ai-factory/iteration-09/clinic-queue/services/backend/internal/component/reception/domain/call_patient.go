package domain

import (
	"time"

	eventsv2 "clinicqueue.dev/backend/internal/component/reception/domain/events/v2"
)

type CallPatient struct {
	QueueEntryID string
	CalledAt     time.Time
	Priority     string
}

func DecideCallPatient(state QueueEntryState, cmd CallPatient) ([]any, error) {
	if state.Status == QueueStatusInitial {
		return nil, ErrQueueEntryNotFound
	}
	if state.Status != QueueStatusWaiting {
		return nil, ErrQueueEntryNotWaiting
	}
	priority, err := NormalizeQueuePriority(cmd.Priority)
	if err != nil {
		return nil, err
	}
	return []any{eventsv2.PatientCalled{
		QueueEntryID: state.QueueEntryID,
		PatientID:    state.PatientID,
		CalledAt:     cmd.CalledAt,
		Priority:     priority,
	}}, nil
}
