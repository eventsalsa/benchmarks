package domain

import (
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// ReturnCopy returns a checked-out copy to the library.
type ReturnCopy struct {
	CopyID     string
	LoanID     string
	PatronID   string
	ReturnedAt string
}

// DecideReturnCopy validates the return, preserves return idempotency, and
// emits LoanReturned with ceil late days plus LateReturnRecorded when late.
func DecideReturnCopy(state CopyState, cmd ReturnCopy) ([]eventsv1.Event, error) {
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	if err := validateLoanID(cmd.LoanID); err != nil {
		return nil, err
	}
	if err := validatePatronID(cmd.PatronID); err != nil {
		return nil, err
	}
	if !state.Registered {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusAvailable {
		if state.LastLoanID == cmd.LoanID && state.LastBorrowerID == cmd.PatronID {
			return nil, nil
		}
		return nil, ErrCopyNotCheckedOut
	}
	if state.LoanID != cmd.LoanID || state.PatronID != cmd.PatronID {
		return nil, ErrWrongBorrowerOrLoan
	}
	returnedAt, err := parseTimestamp(cmd.ReturnedAt)
	if err != nil {
		return nil, err
	}
	dueAt, err := parseTimestamp(state.DueAt)
	if err != nil {
		return nil, err
	}
	lateDays := calculateLateDays(dueAt, returnedAt)
	loanReturned := eventsv1.LoanReturned{
		CopyID:     cmd.CopyID,
		LoanID:     cmd.LoanID,
		PatronID:   cmd.PatronID,
		ReturnedAt: cmd.ReturnedAt,
		DueAt:      state.DueAt,
		LateDays:   lateDays,
	}
	if lateDays == 0 {
		return []eventsv1.Event{loanReturned}, nil
	}
	return []eventsv1.Event{
		loanReturned,
		eventsv1.LateReturnRecorded{
			CopyID:     cmd.CopyID,
			LoanID:     cmd.LoanID,
			PatronID:   cmd.PatronID,
			LateDays:   lateDays,
			ReturnedAt: cmd.ReturnedAt,
		},
	}, nil
}

func calculateLateDays(dueAt, returnedAt time.Time) int64 {
	if !returnedAt.After(dueAt) {
		return 0
	}
	const day = 24 * time.Hour
	diff := returnedAt.Sub(dueAt)
	return int64((diff + day - 1) / day)
}
