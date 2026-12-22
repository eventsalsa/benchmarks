package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// CheckInPatient adds a registered patient to the clinic queue.
type CheckInPatient struct {
	QueueEntryID string
	PatientID    string
	DisplayName  string
	Reason       string
	CheckedInAt  time.Time
}

// DecideCheckInPatient emits PatientCheckedIn once per active queue entry, allowing re-check-in after cancellation.
func DecideCheckInPatient(state QueueEntryState, cmd CheckInPatient) ([]v1.Event, error) {
	if state.CheckedIn && !state.Cancelled && !state.NoShow {
		return nil, nil
	}
	return []v1.Event{
		v1.PatientCheckedIn{
			QueueEntryID: cmd.QueueEntryID,
			PatientID:    cmd.PatientID,
			DisplayName:  cmd.DisplayName,
			Reason:       cmd.Reason,
			CheckedInAt:  cmd.CheckedInAt,
		},
	}, nil
}
