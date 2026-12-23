package v1

import "time"

// KioskCredentialRotated records rotation of an existing kiosk credential.
type KioskCredentialRotated struct {
	CredentialID string    `json:"credential_id"`
	KioskID      string    `json:"kiosk_id"`
	LocationID   string    `json:"location_id"`
	SecretHash   string    `json:"secret_hash"`
	KeyVersion   int64     `json:"key_version"`
	RotatedAt    time.Time `json:"rotated_at"`
}
