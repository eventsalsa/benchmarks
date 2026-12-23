package commands

import "time"

type CheckInPatient struct {
	QueueEntryID string
	PatientID    string
	LocationID   string
	TicketNumber int64
	CheckedInAt  time.Time
}
