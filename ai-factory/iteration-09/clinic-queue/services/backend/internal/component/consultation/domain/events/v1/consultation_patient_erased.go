package v1

import "time"

// ConsultationPatientErased records erasure of a patient's consultation data.
type ConsultationPatientErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
