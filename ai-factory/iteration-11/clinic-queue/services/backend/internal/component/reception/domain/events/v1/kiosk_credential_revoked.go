package eventsv1

import (
	"time"
	"uuid"
)

// KioskCredentialRevoked records revocation of a kiosk credential.
type KioskCredentialRevoked struct {
	PatientID    uuid.UUID `json:"patient_id"`
	CredentialID uuid.UUID `json:"credential_id"`
	RevokedAt    time.Time `json:"revoked_at"`
}
