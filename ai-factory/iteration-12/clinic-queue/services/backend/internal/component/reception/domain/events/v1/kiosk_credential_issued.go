package v1

import (
	"time"
	"uuid"
)

// KioskCredentialIssued is emitted when a new kiosk credential is issued for a patient.
type KioskCredentialIssued struct {
	CredentialID uuid.UUID `json:"credential_id"`
	PatientID    uuid.UUID `json:"patient_id"`
	TokenHash    string    `json:"token_hash"`
	ExpiresAt    time.Time `json:"expires_at"`
	IssuedAt     time.Time `json:"issued_at"`
}
