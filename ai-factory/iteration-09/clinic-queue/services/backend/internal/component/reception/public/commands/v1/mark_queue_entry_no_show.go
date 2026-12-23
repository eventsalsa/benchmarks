package commands

import "time"

type MarkQueueEntryNoShow struct {
	QueueEntryID string
	MarkedAt     time.Time
}
