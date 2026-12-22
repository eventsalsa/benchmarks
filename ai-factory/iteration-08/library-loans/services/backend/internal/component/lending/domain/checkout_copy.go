package domain

import (
	"time"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// CheckoutCopy is the domain command to check out a registered copy.
type CheckoutCopy struct {
	CopyID       string
	PatronID     string
	CheckoutRef  string
	CheckedOutAt time.Time
}

// DecideCheckoutCopy validates and decides events for CheckoutCopy.
func DecideCheckoutCopy(state Copy, cmd CheckoutCopy) ([]CopyEvent, error) {
	if !state.Exists() {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusCheckedOut {
		if state.CheckoutRef == cmd.CheckoutRef && state.BorrowerPatronID == cmd.PatronID {
			return nil, nil
		}
		return nil, ErrCopyUnavailable
	}
	dueAt := cmd.CheckedOutAt.Add(time.Duration(state.MaxLoanDays) * 24 * time.Hour)
	if state.Status == CopyStatusReserved {
		if cmd.PatronID != state.ReadyPatronID {
			return nil, ErrCopyReservedForAnotherPatron
		}
		return []CopyEvent{
			v1.ReservationClaimed{
				CopyID:        cmd.CopyID,
				ReservationID: state.ReadyReservationID,
				PatronID:      cmd.PatronID,
				ClaimedAt:     cmd.CheckedOutAt,
			},
			v1.CopyCheckedOut{
				CopyID:       cmd.CopyID,
				PatronID:     cmd.PatronID,
				CheckoutRef:  cmd.CheckoutRef,
				CheckedOutAt: cmd.CheckedOutAt,
				DueAt:        dueAt,
			},
		}, nil
	}
	return []CopyEvent{v1.CopyCheckedOut{
		CopyID:       cmd.CopyID,
		PatronID:     cmd.PatronID,
		CheckoutRef:  cmd.CheckoutRef,
		CheckedOutAt: cmd.CheckedOutAt,
		DueAt:        dueAt,
	}}, nil
}
