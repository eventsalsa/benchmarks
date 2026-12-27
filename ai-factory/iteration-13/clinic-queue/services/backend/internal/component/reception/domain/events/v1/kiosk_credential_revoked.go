package v1

import "time"

// KioskCredentialRevoked is emitted when a kiosk credential is revoked.
type KioskCredentialRevoked struct {
	CredentialID string    `json:"credential_id"`
	PatientID    string    `json:"patient_id"`
	Reason       string    `json:"reason"`
	RevokedAt    time.Time `json:"revoked_at"`
}
