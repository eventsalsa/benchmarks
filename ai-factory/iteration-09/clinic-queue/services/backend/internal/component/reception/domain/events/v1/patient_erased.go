package v1

import "time"

// PatientErased records GDPR erasure of a patient's personal data.
type PatientErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
