package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type CheckOutLoan struct {
	LoanID          string
	CopyID          string
	PatronID        string
	CheckedOutAt    time.Time
	DueAt           time.Time
	PatronExists    bool
	PatronSuspended bool
	CopyAvailable   bool
	CopyReserved    bool
}

func DecideCheckOutLoan(state LoanState, cmd CheckOutLoan) ([]eventsv1.Event, error) {
	if state.Exists {
		return nil, ErrLoanAlreadyExists
	}
	if !cmd.PatronExists {
		return nil, ErrPatronNotFound
	}
	if cmd.PatronSuspended {
		return nil, ErrPatronSuspended
	}
	if !cmd.CopyAvailable || cmd.CopyReserved {
		return nil, ErrCopyNotAvailable
	}
	if !cmd.DueAt.After(cmd.CheckedOutAt) {
		return nil, ErrInvalidDueDate
	}
	return []eventsv1.Event{eventsv1.LoanCheckedOut{
		LoanID:       state.ID,
		CopyID:       cmd.CopyID,
		PatronID:     cmd.PatronID,
		CheckedOutAt: cmd.CheckedOutAt,
		DueAt:        cmd.DueAt,
	}}, nil
}
