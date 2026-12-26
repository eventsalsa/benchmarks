package v1

import (
	"time"
	"uuid"
)

// PatientCalled is emitted when the next waiting ticket in a daily queue is called.
type PatientCalled struct {
	QueueDate string    `json:"queue_date"`
	TicketID  uuid.UUID `json:"ticket_id"`
	PatientID uuid.UUID `json:"patient_id"`
	CalledAt  time.Time `json:"called_at"`
}
