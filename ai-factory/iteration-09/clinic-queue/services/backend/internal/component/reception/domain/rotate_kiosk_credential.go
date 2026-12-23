package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type RotateKioskCredential struct {
	CredentialID string
	SecretHash   string
	RotatedAt    time.Time
}

func DecideRotateKioskCredential(state KioskCredentialState, cmd RotateKioskCredential) ([]any, error) {
	if !state.Exists {
		return nil, ErrKioskCredentialNotFound
	}
	secretHash := strings.TrimSpace(cmd.SecretHash)
	if secretHash == "" {
		return nil, ErrInvalidKioskCredential
	}
	return []any{eventsv1.KioskCredentialRotated{
		CredentialID: state.CredentialID,
		KioskID:      state.KioskID,
		LocationID:   state.LocationID,
		SecretHash:   secretHash,
		KeyVersion:   state.KeyVersion + 1,
		RotatedAt:    cmd.RotatedAt,
	}}, nil
}
