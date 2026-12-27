package v1

import "time"

// KioskCredentialVerificationFailed is emitted when a kiosk credential secret does not match.
type KioskCredentialVerificationFailed struct {
	CredentialID   string    `json:"credential_id"`
	PatientID      string    `json:"patient_id"`
	FailedAttempts int64     `json:"failed_attempts"`
	FailedAt       time.Time `json:"failed_at"`
}
