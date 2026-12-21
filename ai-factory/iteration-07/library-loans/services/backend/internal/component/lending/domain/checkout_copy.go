package domain

import (
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// CheckoutCopy loans an available copy to a patron.
type CheckoutCopy struct {
	CopyID        string
	LoanID        string
	PatronID      string
	ReservationID string
	LoanDays      int
	CheckedOutAt  string
}

// DecideCheckoutCopy validates identifiers and duration, reconciles a ready
// reservation hold when present, handles already-loaned idempotency, and emits
// CopyCheckedOut (plus ReservationClaimRequested for a matching claim).
func DecideCheckoutCopy(state CopyState, cmd CheckoutCopy, ready *ReadyReservation) ([]eventsv1.Event, error) {
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	if err := validateLoanID(cmd.LoanID); err != nil {
		return nil, err
	}
	if err := validatePatronID(cmd.PatronID); err != nil {
		return nil, err
	}
	if cmd.ReservationID != "" {
		if err := validateReservationID(cmd.ReservationID); err != nil {
			return nil, err
		}
	}
	if cmd.LoanDays < 1 || cmd.LoanDays > 30 {
		return nil, ErrInvalidLoanDuration
	}
	if !state.Registered {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusCheckedOut {
		if state.LoanID == cmd.LoanID && state.PatronID == cmd.PatronID {
			return nil, nil
		}
		return nil, ErrCopyAlreadyCheckedOut
	}
	if ready != nil {
		if cmd.ReservationID != ready.ReservationID || cmd.PatronID != ready.PatronID {
			return nil, ErrCopyReservedForAnotherPatron
		}
	}
	checkedOutAt, err := parseTimestamp(cmd.CheckedOutAt)
	if err != nil {
		return nil, err
	}
	dueAt := checkedOutAt.Add(time.Duration(cmd.LoanDays) * 24 * time.Hour).Format(time.RFC3339Nano)
	checkedOut := eventsv1.CopyCheckedOut{
		CopyID:       cmd.CopyID,
		LoanID:       cmd.LoanID,
		PatronID:     cmd.PatronID,
		CheckedOutAt: cmd.CheckedOutAt,
		DueAt:        dueAt,
	}
	if ready != nil {
		return []eventsv1.Event{
			checkedOut,
			eventsv1.ReservationClaimRequested{
				CopyID:        cmd.CopyID,
				ReservationID: ready.ReservationID,
				LoanID:        cmd.LoanID,
				PatronID:      cmd.PatronID,
				ClaimedAt:     cmd.CheckedOutAt,
			},
		}, nil
	}
	return []eventsv1.Event{checkedOut}, nil
}
