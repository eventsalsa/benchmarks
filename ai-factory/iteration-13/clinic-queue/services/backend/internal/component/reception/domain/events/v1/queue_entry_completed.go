package v1

import "time"

// QueueEntryCompleted is emitted when a called queue entry completes its consultation.
type QueueEntryCompleted struct {
	QueueID      string    `json:"queue_id"`
	EntryID      string    `json:"entry_id"`
	PatientID    string    `json:"patient_id"`
	TicketNumber string    `json:"ticket_number"`
	CompletedAt  time.Time `json:"completed_at"`
}
