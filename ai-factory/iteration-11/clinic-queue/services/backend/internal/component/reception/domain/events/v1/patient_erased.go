package eventsv1

import (
	"time"
	"uuid"
)

// PatientErased records GDPR erasure of a patient's personal data.
type PatientErased struct {
	PatientID uuid.UUID `json:"patient_id"`
	Reason    string    `json:"reason"`
	ErasedAt  time.Time `json:"erased_at"`
}
