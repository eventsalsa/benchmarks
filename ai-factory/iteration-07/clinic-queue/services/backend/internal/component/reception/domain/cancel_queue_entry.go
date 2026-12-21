package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

type CancelQueueEntry struct {
	EntryID     string
	ReasonCode  string
	CancelledAt string
}

func DecideCancelQueueEntry(state QueueEntry, cmd CancelQueueEntry) ([]v1.Event, error) {
	if !state.CheckedIn {
		return nil, ErrUnknownQueueEntry
	}
	switch state.Status {
	case QueueStatusCancelled:
		return nil, nil
	case QueueStatusCalled:
		return nil, ErrQueueEntryCalled
	case QueueStatusNoShow:
		return nil, ErrQueueEntryNoShow
	}
	reasonCode := strings.TrimSpace(cmd.ReasonCode)
	if reasonCode == "" {
		return nil, ErrInvalidCancelReason
	}
	return []v1.Event{
		v1.QueueEntryCancelled{
			EntryID:     state.EntryID,
			PatientID:   state.PatientID,
			ReasonCode:  reasonCode,
			CancelledAt: cmd.CancelledAt,
		},
	}, nil
}
