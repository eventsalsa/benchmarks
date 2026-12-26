package v1

import (
	"time"
	"uuid"
)

// KioskCredentialRevoked is emitted when a kiosk credential is revoked.
type KioskCredentialRevoked struct {
	CredentialID uuid.UUID `json:"credential_id"`
	PatientID    uuid.UUID `json:"patient_id"`
	RevokedAt    time.Time `json:"revoked_at"`
}
