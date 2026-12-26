package v1

import (
	"time"
	"uuid"
)

// PatientPersonalDataErased is emitted when a patient's personal data is GDPR-erased.
type PatientPersonalDataErased struct {
	PatientID uuid.UUID `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
