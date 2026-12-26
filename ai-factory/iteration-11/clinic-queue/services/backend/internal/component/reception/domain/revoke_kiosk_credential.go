package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// RevokeKioskCredentialCmd represents the intent to revoke a kiosk credential.
type RevokeKioskCredentialCmd struct {
	PatientID    uuid.UUID
	CredentialID uuid.UUID
	RevokedAt    time.Time
}

// DecideRevokeKioskCredential validates and emits KioskCredentialRevoked.
func DecideRevokeKioskCredential(s PatientState, cmd RevokeKioskCredentialCmd) ([]any, error) {
	if !s.Registered {
		return nil, ErrPatientNotFound
	}
	cred, ok := s.Credentials[cmd.CredentialID]
	if !ok {
		return nil, ErrCredentialNotFound
	}
	if cred.Revoked {
		return nil, nil
	}
	return []any{
		eventsv1.KioskCredentialRevoked{
			PatientID:    s.ID,
			CredentialID: cred.CredentialID,
			RevokedAt:    cmd.RevokedAt.UTC(),
		},
	}, nil
}
