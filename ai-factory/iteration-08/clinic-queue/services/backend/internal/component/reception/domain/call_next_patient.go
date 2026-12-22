package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// CallNextPatient calls an active checked-in patient into an examination room.
type CallNextPatient struct {
	QueueEntryID string
	PatientID    string
	Room         string
	DisplayName  string
	CalledAt     time.Time
}

// DecideCallNextPatient emits PatientCalled once per active queue entry.
func DecideCallNextPatient(state QueueEntryState, cmd CallNextPatient) ([]v1.Event, error) {
	if !state.CheckedIn {
		return nil, ErrQueueEntryNotFound
	}
	if state.Cancelled || state.NoShow {
		return nil, ErrQueueEntryNotActive
	}
	if state.PatientID != cmd.PatientID {
		return nil, ErrQueueEntryPatientMismatch
	}
	if state.Called {
		return nil, nil
	}
	return []v1.Event{
		v1.PatientCalled{
			QueueEntryID: state.QueueEntryID,
			PatientID:    state.PatientID,
			Room:         cmd.Room,
			DisplayName:  cmd.DisplayName,
			CalledAt:     cmd.CalledAt,
		},
	}, nil
}
