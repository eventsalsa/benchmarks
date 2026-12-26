package v1

import (
	"time"
	"uuid"
)

// TicketCancelled is emitted when a waiting or called ticket is cancelled.
type TicketCancelled struct {
	QueueDate   string    `json:"queue_date"`
	TicketID    uuid.UUID `json:"ticket_id"`
	PatientID   uuid.UUID `json:"patient_id"`
	Reason      string    `json:"reason"`
	CancelledAt time.Time `json:"cancelled_at"`
}
