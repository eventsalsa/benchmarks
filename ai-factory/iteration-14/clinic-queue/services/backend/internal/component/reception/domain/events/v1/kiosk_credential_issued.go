package eventsv1

import "time"

// KioskCredentialIssued is emitted when a new kiosk credential is issued.
type KioskCredentialIssued struct {
	CredentialID string    `json:"credential_id"`
	KioskID      string    `json:"kiosk_id"`
	Label        string    `json:"label"`
	ExpiresAt    time.Time `json:"expires_at"`
	IssuedAt     time.Time `json:"issued_at"`
}
