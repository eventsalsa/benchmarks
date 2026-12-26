package v1

import (
	"time"
	"uuid"
)

// PatientErased is emitted when a patient's personal data is erased under GDPR.
type PatientErased struct {
	PatientID uuid.UUID `json:"patient_id"`
	Reason    string    `json:"reason"`
	ErasedAt  time.Time `json:"erased_at"`
}
