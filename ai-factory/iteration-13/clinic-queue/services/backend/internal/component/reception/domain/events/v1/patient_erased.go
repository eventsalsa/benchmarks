package v1

import "time"

// PatientErased is emitted when a patient's personal data is erased under GDPR.
type PatientErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
	Reason    string    `json:"reason"`
}
