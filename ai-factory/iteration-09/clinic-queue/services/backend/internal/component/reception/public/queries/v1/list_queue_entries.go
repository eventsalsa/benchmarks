package queries

import "time"

type ListQueueEntries struct {
	LocationID string
	Status     string
}

type QueueEntryView struct {
	QueueEntryID string
	PatientID    string
	LocationID   string
	TicketNumber int64
	Status       string
	Priority     string
	CheckedInAt  time.Time
	CalledAt     *time.Time
	CancelledAt  *time.Time
	NoShowAt     *time.Time
}
