package commands

import "time"

// MarkNoShow is the published command to mark a checked-in patient as a no-show.
type MarkNoShow struct {
	QueueEntryID string
	MarkedAt     time.Time
}
