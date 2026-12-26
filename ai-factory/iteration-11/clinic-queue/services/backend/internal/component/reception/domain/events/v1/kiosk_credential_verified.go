package eventsv1

import (
	"time"
	"uuid"
)

// KioskCredentialVerified records successful verification of a kiosk credential.
type KioskCredentialVerified struct {
	PatientID    uuid.UUID `json:"patient_id"`
	CredentialID uuid.UUID `json:"credential_id"`
	VerifiedAt   time.Time `json:"verified_at"`
}
