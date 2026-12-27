package eventsv1

import "time"

// QueueEntryCancelled is emitted when a queue entry is cancelled.
type QueueEntryCancelled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	Reason       string    `json:"reason"`
	CancelledAt  time.Time `json:"cancelled_at"`
}
