package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// RotateKioskToken replaces the active kiosk credential after rotating its DEK.
type RotateKioskToken struct {
	KioskID   string
	Token     string
	RotatedAt time.Time
}

// DecideRotateKioskToken emits KioskTokenRotated only for an active kiosk token.
func DecideRotateKioskToken(state KioskTokenState, cmd RotateKioskToken) ([]v1.Event, error) {
	if !state.Active {
		return nil, ErrKioskTokenNotActive
	}
	return []v1.Event{
		v1.KioskTokenRotated{KioskID: cmd.KioskID, Token: cmd.Token, RotatedAt: cmd.RotatedAt},
	}, nil
}
