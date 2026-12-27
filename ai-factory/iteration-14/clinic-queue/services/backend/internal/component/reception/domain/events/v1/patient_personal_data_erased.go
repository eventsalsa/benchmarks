package eventsv1

import "time"

// PatientPersonalDataErased is emitted when a patient's personal data is erased under GDPR.
type PatientPersonalDataErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
