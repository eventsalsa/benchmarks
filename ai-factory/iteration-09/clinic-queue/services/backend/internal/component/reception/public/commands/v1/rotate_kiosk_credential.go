package commands

import "time"

type RotateKioskCredential struct {
	CredentialID string
	SecretHash   string
	RotatedAt    time.Time
}
