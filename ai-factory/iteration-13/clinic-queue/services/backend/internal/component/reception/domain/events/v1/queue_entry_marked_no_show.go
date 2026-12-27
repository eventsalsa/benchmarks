package v1

import "time"

// QueueEntryMarkedNoShow is emitted when a called patient fails to appear.
type QueueEntryMarkedNoShow struct {
	QueueID      string    `json:"queue_id"`
	EntryID      string    `json:"entry_id"`
	PatientID    string    `json:"patient_id"`
	TicketNumber string    `json:"ticket_number"`
	MarkedAt     time.Time `json:"marked_at"`
}
