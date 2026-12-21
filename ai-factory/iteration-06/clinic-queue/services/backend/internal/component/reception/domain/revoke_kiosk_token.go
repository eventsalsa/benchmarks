package domain

import (
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// RevokeKioskToken revokes an active kiosk token session.
type RevokeKioskToken struct {
	KioskID   string
	RevokedAt time.Time
}

// DecideRevokeKioskToken validates a revoke command against the kiosk state.
// An already revoked session is an idempotent no-op.
func DecideRevokeKioskToken(state KioskSession, cmd RevokeKioskToken) ([]any, error) {
	if !state.Issued {
		return nil, ErrKioskSessionNotFound
	}
	if !state.Active {
		return nil, nil
	}
	return []any{eventsv1.KioskTokenRevoked{
		KioskID:   cmd.KioskID,
		RevokedAt: cmd.RevokedAt,
	}}, nil
}
