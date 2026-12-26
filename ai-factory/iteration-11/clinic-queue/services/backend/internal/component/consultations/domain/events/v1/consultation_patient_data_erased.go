package eventsv1

import (
	"time"
	"uuid"
)

// ConsultationPatientDataErased records GDPR erasure of a patient's personal data inside a consultation.
type ConsultationPatientDataErased struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	ErasedAt       time.Time `json:"erased_at"`
}
