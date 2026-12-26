package eventsv1

import (
	"time"
	"uuid"
)

// ConsultationStarted records a clinician starting a prepared consultation.
type ConsultationStarted struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	ClinicianID    string    `json:"clinician_id"`
	StartedAt      time.Time `json:"started_at"`
}
