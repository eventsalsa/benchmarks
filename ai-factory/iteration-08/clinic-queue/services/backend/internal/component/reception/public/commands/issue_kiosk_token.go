package commands

import "time"

// IssueKioskToken is the published command to provision an operational kiosk token.
type IssueKioskToken struct {
	KioskID  string
	Token    string
	IssuedAt time.Time
}
