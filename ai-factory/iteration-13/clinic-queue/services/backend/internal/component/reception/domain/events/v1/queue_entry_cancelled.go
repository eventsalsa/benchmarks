package v1

import "time"

// QueueEntryCancelled is emitted when a waiting or called queue entry is cancelled.
type QueueEntryCancelled struct {
	QueueID      string    `json:"queue_id"`
	EntryID      string    `json:"entry_id"`
	PatientID    string    `json:"patient_id"`
	TicketNumber string    `json:"ticket_number"`
	Reason       string    `json:"reason"`
	CancelledAt  time.Time `json:"cancelled_at"`
}
