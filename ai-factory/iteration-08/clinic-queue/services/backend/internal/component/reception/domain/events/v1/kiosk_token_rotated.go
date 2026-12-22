package v1

import "time"

// KioskTokenRotated records a rotated self-service kiosk credential.
type KioskTokenRotated struct {
	KioskID   string    `json:"kiosk_id"`
	Token     string    `json:"token"`
	RotatedAt time.Time `json:"rotated_at"`
}

func (KioskTokenRotated) isReceptionEvent() {}
