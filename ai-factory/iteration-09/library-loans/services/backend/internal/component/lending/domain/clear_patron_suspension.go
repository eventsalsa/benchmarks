package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type ClearPatronSuspension struct {
	PatronID  string
	ClearedAt time.Time
}

func DecideClearPatronSuspension(state PatronState, cmd ClearPatronSuspension) ([]eventsv1.Event, error) {
	if !state.Registered {
		return nil, ErrPatronNotFound
	}
	if !state.Suspended {
		return nil, nil
	}
	return []eventsv1.Event{eventsv1.PatronSuspensionCleared{
		PatronID:  state.ID,
		ClearedAt: cmd.ClearedAt,
	}}, nil
}
