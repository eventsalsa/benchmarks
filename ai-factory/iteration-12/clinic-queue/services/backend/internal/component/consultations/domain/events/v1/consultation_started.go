package v1

import (
	"time"
	"uuid"
)

// ConsultationStarted is emitted when a clinician starts a consultation for a called ticket.
type ConsultationStarted struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	TicketID       uuid.UUID `json:"ticket_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	ClinicianID    uuid.UUID `json:"clinician_id"`
	StartedAt      time.Time `json:"started_at"`
}
