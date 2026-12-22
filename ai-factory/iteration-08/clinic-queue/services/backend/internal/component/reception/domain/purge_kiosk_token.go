package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// PurgeKioskToken deletes the kiosk's reusable DEK without recording an erasure tombstone.
type PurgeKioskToken struct {
	KioskID  string
	PurgedAt time.Time
}

// DecidePurgeKioskToken emits KioskTokenPurged once for an issued kiosk token.
func DecidePurgeKioskToken(state KioskTokenState, cmd PurgeKioskToken) ([]v1.Event, error) {
	if state.Purged {
		return nil, nil
	}
	if !state.Active {
		return nil, ErrKioskTokenNotFound
	}
	return []v1.Event{
		v1.KioskTokenPurged{KioskID: cmd.KioskID, PurgedAt: cmd.PurgedAt},
	}, nil
}
