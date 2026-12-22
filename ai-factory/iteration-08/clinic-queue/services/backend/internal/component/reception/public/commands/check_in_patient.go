package commands

import "time"

// CheckInPatient is the published command to add a patient to the clinic queue.
type CheckInPatient struct {
	QueueEntryID string
	PatientID    string
	DisplayName  string
	Reason       string
	CheckedInAt  time.Time
}
