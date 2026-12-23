package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type QuarantineCopy struct {
	CopyID        string
	LoanID        string
	QuarantinedAt time.Time
}

func DecideQuarantineCopy(state CopyState, cmd QuarantineCopy) ([]eventsv1.Event, error) {
	if !state.Exists {
		return nil, ErrCopyNotFound
	}
	switch state.Status {
	case CopyStatusQuarantined:
		return nil, nil
	case CopyStatusAvailable:
		return nil, ErrCopyNotOnLoan
	default:
		if state.ActiveLoanID != "" && cmd.LoanID != "" && state.ActiveLoanID != cmd.LoanID {
			return nil, nil
		}
		return []eventsv1.Event{eventsv1.CopyQuarantined{
			CopyID:        state.ID,
			LoanID:        cmd.LoanID,
			QuarantinedAt: cmd.QuarantinedAt,
		}}, nil
	}
}
