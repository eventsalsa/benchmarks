package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

const (
	lateFeePerDayCents = int64(50)
	maxLateFeeCents    = int64(2000)
	hoursPerDay        = 24 * time.Hour
)

type ReturnLoan struct {
	LoanID     string
	ReturnedAt time.Time
	Condition  string
}

func DecideReturnLoan(state LoanState, cmd ReturnLoan) ([]eventsv1.Event, error) {
	if !state.Exists {
		return nil, ErrLoanNotFound
	}
	if state.Status == LoanStatusReturned {
		return nil, ErrLoanAlreadyReturned
	}
	if !isValidReturnCondition(cmd.Condition) {
		return nil, ErrInvalidReturnCondition
	}
	if cmd.ReturnedAt.Before(state.CheckedOutAt) {
		return nil, ErrInvalidReturnTime
	}
	days, fee := CalculateOverdue(cmd.ReturnedAt, state.DueAt)
	return []eventsv1.Event{eventsv1.LoanReturned{
		LoanID:       state.ID,
		CopyID:       state.CopyID,
		PatronID:     state.PatronID,
		DueAt:        state.DueAt,
		ReturnedAt:   cmd.ReturnedAt,
		Condition:    cmd.Condition,
		OverdueDays:  days,
		LateFeeCents: fee,
	}}, nil
}

// CalculateOverdue returns overdue days and the assessed late fee.
// A loan is overdue only when returnedAt is strictly after dueAt.
func CalculateOverdue(returnedAt, dueAt time.Time) (int64, int64) {
	if !returnedAt.After(dueAt) {
		return 0, 0
	}
	elapsed := returnedAt.Sub(dueAt)
	days := int64((elapsed + hoursPerDay - 1) / hoursPerDay)
	fee := days * lateFeePerDayCents
	if fee > maxLateFeeCents {
		fee = maxLateFeeCents
	}
	return days, fee
}
