package commands

import "time"

// PurgeKioskToken is the published command to delete a kiosk's reusable operational key.
type PurgeKioskToken struct {
	KioskID  string
	PurgedAt time.Time
}
