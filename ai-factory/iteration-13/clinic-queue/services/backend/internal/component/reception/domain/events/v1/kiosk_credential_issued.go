package v1

import "time"

// KioskCredentialIssued is emitted when a new kiosk credential verifier hash is issued.
type KioskCredentialIssued struct {
	CredentialID string    `json:"credential_id"`
	PatientID    string    `json:"patient_id"`
	VerifierHash string    `json:"verifier_hash"`
	ExpiresAt    time.Time `json:"expires_at"`
	IssuedAt     time.Time `json:"issued_at"`
}
