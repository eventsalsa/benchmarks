// Package v2 defines version 2 domain events for the reception bounded context.
package v2

import (
	"time"
	"uuid"
)

// PatientCheckedIn is emitted when a patient checks into a daily priority clinic queue.
type PatientCheckedIn struct {
	QueueDate      string    `json:"queue_date"`
	TicketID       uuid.UUID `json:"ticket_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	SequenceNumber int64     `json:"sequence_number"`
	Priority       string    `json:"priority"`
	CheckedInAt    time.Time `json:"checked_in_at"`
}
