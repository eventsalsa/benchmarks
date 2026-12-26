package v1

import (
	"time"
	"uuid"
)

// ConsultationPatientDataErased is emitted when a patient's personal clinical data is scrubbed.
type ConsultationPatientDataErased struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	ErasedAt       time.Time `json:"erased_at"`
}
