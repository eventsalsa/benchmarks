package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

type CallNextPatient struct {
	EntryID  string
	Room     string
	CalledAt string
}

func DecideCallNextPatient(state QueueEntry, cmd CallNextPatient) ([]v1.Event, error) {
	if !state.CheckedIn {
		return nil, ErrUnknownQueueEntry
	}
	switch state.Status {
	case QueueStatusCalled:
		return nil, nil
	case QueueStatusCancelled:
		return nil, ErrQueueEntryCancelled
	case QueueStatusNoShow:
		return nil, ErrQueueEntryNoShow
	}
	room := strings.TrimSpace(cmd.Room)
	if room == "" {
		return nil, ErrInvalidRoom
	}
	return []v1.Event{
		v1.PatientCalled{
			EntryID:   state.EntryID,
			PatientID: state.PatientID,
			Room:      room,
			CalledAt:  cmd.CalledAt,
		},
	}, nil
}
