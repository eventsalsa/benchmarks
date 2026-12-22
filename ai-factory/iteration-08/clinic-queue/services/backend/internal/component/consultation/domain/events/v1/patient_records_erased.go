package v1

import "time"

// PatientRecordsErased records that a patient's consultation encryption key, snapshots, and PII were destroyed.
type PatientRecordsErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}

func (PatientRecordsErased) isConsultationEvent() {}
