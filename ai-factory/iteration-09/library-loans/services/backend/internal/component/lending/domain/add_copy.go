package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type AddCopy struct {
	CopyID  string
	Title   string
	ISBN    *string
	AddedAt time.Time
}

func DecideAddCopy(state CopyState, cmd AddCopy) ([]eventsv1.Event, error) {
	if state.Exists {
		return nil, ErrCopyAlreadyExists
	}
	if !isValidCopyTitle(cmd.Title) {
		return nil, ErrInvalidCopyTitle
	}
	return []eventsv1.Event{eventsv1.CopyAdded{
		CopyID:  state.ID,
		Title:   cmd.Title,
		ISBN:    cmd.ISBN,
		AddedAt: cmd.AddedAt,
	}}, nil
}
