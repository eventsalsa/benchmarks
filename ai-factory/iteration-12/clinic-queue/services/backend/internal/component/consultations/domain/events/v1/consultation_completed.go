package v1

import (
	"time"
	"uuid"
)

// ConsultationCompleted is emitted when a consultation with a recorded outcome is completed.
type ConsultationCompleted struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	CompletedAt    time.Time `json:"completed_at"`
}
