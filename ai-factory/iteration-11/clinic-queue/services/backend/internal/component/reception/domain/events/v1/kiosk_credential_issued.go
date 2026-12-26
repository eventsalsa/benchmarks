package eventsv1

import (
	"time"
	"uuid"
)

// KioskCredentialIssued records issuance of a self-service kiosk credential hash.
type KioskCredentialIssued struct {
	PatientID    uuid.UUID `json:"patient_id"`
	CredentialID uuid.UUID `json:"credential_id"`
	TokenHash    string    `json:"token_hash"`
	IssuedAt     time.Time `json:"issued_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}
