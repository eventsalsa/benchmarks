package v1

import (
	"time"
	"uuid"
)

// KioskCredentialVerified is emitted when a presented kiosk credential passes verification.
type KioskCredentialVerified struct {
	CredentialID uuid.UUID `json:"credential_id"`
	PatientID    uuid.UUID `json:"patient_id"`
	VerifiedAt   time.Time `json:"verified_at"`
}
