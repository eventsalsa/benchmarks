package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type MarkCopyOnLoan struct {
	CopyID       string
	LoanID       string
	MarkedAt     time.Time
	LoanReturned bool
}

func DecideMarkCopyOnLoan(state CopyState, cmd MarkCopyOnLoan) ([]eventsv1.Event, error) {
	if !state.Exists {
		return nil, ErrCopyNotFound
	}
	if cmd.LoanReturned {
		return nil, nil
	}
	switch state.Status {
	case CopyStatusOnLoan:
		return nil, nil
	case CopyStatusQuarantined:
		return nil, ErrCopyQuarantined
	default:
		return []eventsv1.Event{eventsv1.CopyMarkedOnLoan{
			CopyID:   state.ID,
			LoanID:   cmd.LoanID,
			MarkedAt: cmd.MarkedAt,
		}}, nil
	}
}
