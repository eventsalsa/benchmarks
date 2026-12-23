package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type AssessLateFee struct {
	LoanID      string
	PatronID    string
	AmountCents int64
	OverdueDays int64
	AssessedAt  time.Time
}

func DecideAssessLateFee(state LateFeeState, cmd AssessLateFee) ([]eventsv1.Event, error) {
	if cmd.AmountCents <= 0 || cmd.OverdueDays <= 0 {
		return nil, ErrInvalidLateFee
	}
	if state.Exists {
		if state.AmountCents == cmd.AmountCents {
			return nil, nil
		}
		return nil, ErrLateFeeConflict
	}
	return []eventsv1.Event{eventsv1.LateFeeAssessed{
		LoanID:      state.ID,
		PatronID:    cmd.PatronID,
		AmountCents: cmd.AmountCents,
		OverdueDays: cmd.OverdueDays,
		AssessedAt:  cmd.AssessedAt,
	}}, nil
}
