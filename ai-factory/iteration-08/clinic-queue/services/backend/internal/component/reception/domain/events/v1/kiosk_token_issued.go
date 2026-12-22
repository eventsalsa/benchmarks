package v1

import "time"

// KioskTokenIssued records a provisioned self-service kiosk credential.
type KioskTokenIssued struct {
	KioskID  string    `json:"kiosk_id"`
	Token    string    `json:"token"`
	IssuedAt time.Time `json:"issued_at"`
}

func (KioskTokenIssued) isReceptionEvent() {}
