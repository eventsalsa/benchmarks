package eventsv1

import "time"

// ConsultationPatientDataErased is emitted when a patient's personal data is erased in consultations.
type ConsultationPatientDataErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
