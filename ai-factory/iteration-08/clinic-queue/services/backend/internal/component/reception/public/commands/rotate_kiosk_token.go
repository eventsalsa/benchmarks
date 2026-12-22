package commands

import "time"

// RotateKioskToken is the published command to rotate an operational kiosk token.
type RotateKioskToken struct {
	KioskID   string
	Token     string
	RotatedAt time.Time
}
