package commands

import "time"

type IssueKioskCredential struct {
	CredentialID string
	KioskID      string
	LocationID   string
	SecretHash   string
	IssuedAt     time.Time
}
