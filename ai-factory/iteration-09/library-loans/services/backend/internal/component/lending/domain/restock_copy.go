package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type RestockCopy struct {
	CopyID      string
	LoanID      string
	RestockedAt time.Time
}

func DecideRestockCopy(state CopyState, cmd RestockCopy) ([]eventsv1.Event, error) {
	if !state.Exists {
		return nil, ErrCopyNotFound
	}
	switch state.Status {
	case CopyStatusAvailable:
		return nil, nil
	case CopyStatusQuarantined:
		return nil, ErrCopyQuarantined
	default:
		if state.ActiveLoanID != "" && cmd.LoanID != "" && state.ActiveLoanID != cmd.LoanID {
			return nil, nil
		}
		return []eventsv1.Event{eventsv1.CopyRestocked{
			CopyID:      state.ID,
			LoanID:      cmd.LoanID,
			RestockedAt: cmd.RestockedAt,
		}}, nil
	}
}
