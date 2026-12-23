package queries

import "time"

type GetKioskCredential struct {
	CredentialID string
}

type KioskCredentialView struct {
	CredentialID string
	KioskID      string
	LocationID   string
	SecretHash   string
	KeyVersion   int64
	IssuedAt     time.Time
	RotatedAt    *time.Time
}
