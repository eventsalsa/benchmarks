package commands

import "time"

// CancelCheckIn is the published command to cancel a patient's queue check-in.
type CancelCheckIn struct {
	QueueEntryID string
	CancelledAt  time.Time
}
