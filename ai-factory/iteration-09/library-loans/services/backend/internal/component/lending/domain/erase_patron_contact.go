package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type ErasePatronContact struct {
	PatronID string
	ErasedAt time.Time
}

func DecideErasePatronContact(state PatronState, cmd ErasePatronContact) ([]eventsv1.Event, error) {
	if !state.Registered {
		return nil, ErrPatronNotFound
	}
	if state.ContactErased {
		return nil, nil
	}
	return []eventsv1.Event{eventsv1.PatronContactErased{
		PatronID: state.ID,
		ErasedAt: cmd.ErasedAt,
	}}, nil
}
