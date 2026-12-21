package domain

import (
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// KioskSession is the aggregate state for one kiosk's operational token.
type KioskSession struct {
	KioskID   string
	Issued    bool
	Active    bool
	IssuedAt  time.Time
	RevokedAt time.Time
}

// InitialKioskSession returns the empty state for a new kiosk session stream.
func InitialKioskSession(id string) KioskSession {
	return KioskSession{KioskID: id}
}

// EvolveKioskSession folds a reception domain event into the kiosk session state.
func EvolveKioskSession(state KioskSession, event any) KioskSession {
	switch ev := event.(type) {
	case eventsv1.KioskTokenIssued:
		state.KioskID = ev.KioskID
		state.Issued = true
		state.Active = true
		state.IssuedAt = ev.IssuedAt
		state.RevokedAt = time.Time{}
	case eventsv1.KioskTokenRevoked:
		state.KioskID = ev.KioskID
		state.Active = false
		state.RevokedAt = ev.RevokedAt
	}
	return state
}
