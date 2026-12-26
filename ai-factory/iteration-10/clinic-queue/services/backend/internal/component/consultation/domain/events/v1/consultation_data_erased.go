package v1

import (
	"time"
	"uuid"
)

// ConsultationDataErased is emitted when GDPR erasure scrubs a consultation's sensitive data.
type ConsultationDataErased struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	Reason         string    `json:"reason"`
	ErasedAt       time.Time `json:"erased_at"`
}
