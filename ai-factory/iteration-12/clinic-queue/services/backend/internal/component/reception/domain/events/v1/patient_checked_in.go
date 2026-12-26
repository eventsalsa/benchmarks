package v1

import (
	"time"
	"uuid"
)

// PatientCheckedIn is emitted when a patient checks into a daily clinic queue.
type PatientCheckedIn struct {
	QueueDate      string    `json:"queue_date"`
	TicketID       uuid.UUID `json:"ticket_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	SequenceNumber int64     `json:"sequence_number"`
	CheckedInAt    time.Time `json:"checked_in_at"`
}
