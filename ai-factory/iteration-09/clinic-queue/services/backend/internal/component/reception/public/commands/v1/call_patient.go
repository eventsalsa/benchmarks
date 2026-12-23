package commands

import "time"

type CallPatient struct {
	QueueEntryID string
	CalledAt     time.Time
	Priority     string
}
