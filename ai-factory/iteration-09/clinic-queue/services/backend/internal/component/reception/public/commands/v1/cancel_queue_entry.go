package commands

import "time"

type CancelQueueEntry struct {
	QueueEntryID string
	CancelledAt  time.Time
}
