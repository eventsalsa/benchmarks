// Package v1 holds immutable v1 domain events for the consultations bounded context.
package v1

import (
	"time"
	"uuid"
)

// CalledTicketRecorded is emitted when a patient_called integration event is accepted.
type CalledTicketRecorded struct {
	TicketID  uuid.UUID `json:"ticket_id"`
	PatientID uuid.UUID `json:"patient_id"`
	QueueDate string    `json:"queue_date"`
	CalledAt  time.Time `json:"called_at"`
}
