package eventsv1

import "time"

// KioskCredentialVerified is emitted when a kiosk credential passes verification.
type KioskCredentialVerified struct {
	CredentialID string    `json:"credential_id"`
	KioskID      string    `json:"kiosk_id"`
	VerifiedAt   time.Time `json:"verified_at"`
}
