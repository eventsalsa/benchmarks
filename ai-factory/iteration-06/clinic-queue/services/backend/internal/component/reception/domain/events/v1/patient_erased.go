package v1

import "time"

// PatientErased records that a registered patient's sensitive PII was erased.
// It carries no patient PII beyond the opaque identifier and erasure timestamp.
type PatientErased struct {
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
