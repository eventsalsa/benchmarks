package v1

import "time"

// QueueEntryCancelled records staff cancelling a queue entry.
type QueueEntryCancelled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	CancelledAt  time.Time `json:"cancelled_at"`
}
