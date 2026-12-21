package v1

import "time"

// KioskTokenRevoked records that an active kiosk token was revoked.
type KioskTokenRevoked struct {
	KioskID   string    `json:"kiosk_id"`
	RevokedAt time.Time `json:"revoked_at"`
}
