package v1

import "time"

// CheckInCancelled records that a patient removed themselves from the queue.
type CheckInCancelled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	CancelledAt  time.Time `json:"cancelled_at"`
}

func (CheckInCancelled) isReceptionEvent() {}
