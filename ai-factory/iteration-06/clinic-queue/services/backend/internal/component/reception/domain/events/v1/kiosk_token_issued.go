package v1

import "time"

// KioskTokenIssued records that a reusable kiosk token was issued or rotated.
type KioskTokenIssued struct {
	KioskID     string    `json:"kiosk_id"`
	TokenSecret string    `json:"token_secret"`
	IssuedAt    time.Time `json:"issued_at"`
}
