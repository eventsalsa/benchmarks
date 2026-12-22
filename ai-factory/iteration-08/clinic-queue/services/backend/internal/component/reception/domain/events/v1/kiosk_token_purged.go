package v1

import "time"

// KioskTokenPurged records the removal of a kiosk's reusable operational encryption key.
type KioskTokenPurged struct {
	KioskID  string    `json:"kiosk_id"`
	PurgedAt time.Time `json:"purged_at"`
}

func (KioskTokenPurged) isReceptionEvent() {}
