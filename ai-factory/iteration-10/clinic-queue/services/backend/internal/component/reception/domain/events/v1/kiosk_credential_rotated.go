package v1

import (
	"time"
	"uuid"
)

// KioskCredentialRotated is emitted when a kiosk credential secret is rotated.
type KioskCredentialRotated struct {
	CredentialID   uuid.UUID `json:"credential_id"`
	SecretMaterial string    `json:"secret_material"`
	KeyVersion     int64     `json:"key_version"`
	RotatedAt      time.Time `json:"rotated_at"`
}
