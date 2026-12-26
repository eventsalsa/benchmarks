package v1

import (
	"time"
	"uuid"
)

// KioskCredentialIssued is emitted when a new kiosk credential is created.
type KioskCredentialIssued struct {
	CredentialID   uuid.UUID `json:"credential_id"`
	KioskLabel     string    `json:"kiosk_label"`
	SecretMaterial string    `json:"secret_material"`
	KeyVersion     int64     `json:"key_version"`
	IssuedAt       time.Time `json:"issued_at"`
}
