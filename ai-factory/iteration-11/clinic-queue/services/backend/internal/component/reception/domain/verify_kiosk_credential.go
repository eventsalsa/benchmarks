package domain

import (
	"crypto/subtle"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// VerifyKioskCredentialCmd represents the intent to verify a kiosk credential.
type VerifyKioskCredentialCmd struct {
	PatientID    uuid.UUID
	CredentialID uuid.UUID
	TokenHash    string
	VerifiedAt   time.Time
}

// DecideVerifyKioskCredential validates and emits KioskCredentialVerified.
func DecideVerifyKioskCredential(s PatientState, cmd VerifyKioskCredentialCmd) ([]any, error) {
	if !s.Registered {
		return nil, ErrPatientNotFound
	}
	if s.Erased {
		return nil, ErrPatientDataErased
	}
	cred, ok := s.Credentials[cmd.CredentialID]
	if !ok {
		return nil, ErrInvalidCredential
	}
	if cred.Revoked || cmd.VerifiedAt.After(cred.ExpiresAt) {
		return nil, ErrInvalidCredential
	}
	if subtle.ConstantTimeCompare([]byte(cred.TokenHash), []byte(cmd.TokenHash)) != 1 {
		return nil, ErrInvalidCredential
	}
	return []any{
		eventsv1.KioskCredentialVerified{
			PatientID:    s.ID,
			CredentialID: cred.CredentialID,
			VerifiedAt:   cmd.VerifiedAt.UTC(),
		},
	}, nil
}
