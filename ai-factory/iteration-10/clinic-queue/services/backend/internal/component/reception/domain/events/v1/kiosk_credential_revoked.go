package v1

import (
	"time"
	"uuid"
)

// KioskCredentialRevoked is emitted when a kiosk credential is permanently revoked.
type KioskCredentialRevoked struct {
	CredentialID uuid.UUID `json:"credential_id"`
	Reason       string    `json:"reason"`
	RevokedAt    time.Time `json:"revoked_at"`
}
