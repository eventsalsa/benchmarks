package v1

import "time"

// PatientDataErased is emitted when a patient's personal and clinical data are erased in consultations.
type PatientDataErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
