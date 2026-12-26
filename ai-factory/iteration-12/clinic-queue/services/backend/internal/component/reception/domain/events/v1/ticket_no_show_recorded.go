package v1

import (
	"time"
	"uuid"
)

// TicketNoShowRecorded is emitted when a called ticket is marked as no-show.
type TicketNoShowRecorded struct {
	QueueDate  string    `json:"queue_date"`
	TicketID   uuid.UUID `json:"ticket_id"`
	PatientID  uuid.UUID `json:"patient_id"`
	RecordedAt time.Time `json:"recorded_at"`
}
