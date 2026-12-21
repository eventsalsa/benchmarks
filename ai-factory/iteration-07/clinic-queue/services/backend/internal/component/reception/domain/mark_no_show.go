package domain

import v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"

type MarkNoShow struct {
	EntryID  string
	MarkedAt string
}

func DecideMarkNoShow(state QueueEntry, cmd MarkNoShow) ([]v1.Event, error) {
	if !state.CheckedIn {
		return nil, ErrUnknownQueueEntry
	}
	switch state.Status {
	case QueueStatusNoShow:
		return nil, nil
	case QueueStatusCancelled:
		return nil, ErrQueueEntryCancelled
	case QueueStatusCalled:
		return nil, ErrQueueEntryCalled
	}
	return []v1.Event{
		v1.PatientMarkedNoShow{
			EntryID:   state.EntryID,
			PatientID: state.PatientID,
			MarkedAt:  cmd.MarkedAt,
		},
	}, nil
}
