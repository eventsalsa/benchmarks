package v1

import "time"

// PatientErased records that a patient's encryption keys, snapshots, and live PII were destroyed.
type PatientErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}

func (PatientErased) isReceptionEvent() {}
