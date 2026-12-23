package v1

import "time"

// KioskCredentialIssued records issuance of a location-scoped kiosk credential.
type KioskCredentialIssued struct {
	CredentialID string    `json:"credential_id"`
	KioskID      string    `json:"kiosk_id"`
	LocationID   string    `json:"location_id"`
	SecretHash   string    `json:"secret_hash"`
	KeyVersion   int64     `json:"key_version"`
	IssuedAt     time.Time `json:"issued_at"`
}
