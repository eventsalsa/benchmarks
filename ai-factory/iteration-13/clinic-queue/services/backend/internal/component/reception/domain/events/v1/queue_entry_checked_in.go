package v1

import "time"

// QueueEntryCheckedIn is emitted when a patient checks into a clinic queue.
type QueueEntryCheckedIn struct {
	QueueID      string    `json:"queue_id"`
	EntryID      string    `json:"entry_id"`
	PatientID    string    `json:"patient_id"`
	TicketNumber string    `json:"ticket_number"`
	Priority     string    `json:"priority"`
	CheckedInAt  time.Time `json:"checked_in_at"`
}
