package v1

import "time"

// KioskCredentialVerified is emitted when a kiosk credential secret matches.
type KioskCredentialVerified struct {
	CredentialID string    `json:"credential_id"`
	PatientID    string    `json:"patient_id"`
	VerifiedAt   time.Time `json:"verified_at"`
}
