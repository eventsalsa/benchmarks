package domain

import (
	"strings"
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

const maxLoanDuration = 30 * 24 * time.Hour

type CheckoutCopy struct {
	CopyID       string
	LoanID       string
	PatronID     string
	CheckedOutAt time.Time
	DueAt        time.Time
}

func DecideCheckoutCopy(state Copy, cmd CheckoutCopy) ([]Event, error) {
	if strings.TrimSpace(cmd.CopyID) == "" ||
		strings.TrimSpace(cmd.LoanID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		cmd.CheckedOutAt.IsZero() ||
		cmd.DueAt.IsZero() {
		return nil, ErrInvalidCheckout
	}
	if !cmd.DueAt.After(cmd.CheckedOutAt) || cmd.DueAt.Sub(cmd.CheckedOutAt) > maxLoanDuration {
		return nil, ErrInvalidLoanDuration
	}
	if state.Status == CopyStatusUnknown {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusCheckedOut {
		return nil, ErrCopyAlreadyCheckedOut
	}
	if state.Status == CopyStatusReserved {
		head, ok := headReadyReservation(state)
		if !ok || head.PatronID != cmd.PatronID {
			return nil, ErrCopyReservedByOther
		}
	}
	if state.Status != CopyStatusAvailable && state.Status != CopyStatusReserved {
		return nil, ErrCopyAlreadyCheckedOut
	}
	return []Event{eventsv1.CopyCheckedOut{
		CopyID:       cmd.CopyID,
		LoanID:       cmd.LoanID,
		PatronID:     cmd.PatronID,
		CheckedOutAt: formatEventTime(cmd.CheckedOutAt),
		DueAt:        formatEventTime(cmd.DueAt),
	}}, nil
}
