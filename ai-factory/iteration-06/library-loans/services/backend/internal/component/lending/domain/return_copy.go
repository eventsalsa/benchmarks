package domain

import (
	"strings"
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

const (
	lateFeePerDayCents = int64(150)
	overdueDayWindow   = 24 * time.Hour
)

type ReturnCopy struct {
	CopyID     string
	LoanID     string
	ReturnedAt time.Time
}

func DecideReturnCopy(state Copy, cmd ReturnCopy) ([]Event, error) {
	if strings.TrimSpace(cmd.LoanID) == "" {
		return nil, ErrInvalidLoanID
	}
	if strings.TrimSpace(cmd.CopyID) == "" || cmd.ReturnedAt.IsZero() {
		return nil, ErrInvalidReturn
	}
	if state.Status == CopyStatusUnknown {
		return nil, ErrCopyNotFound
	}
	if record, exists := state.Loans[cmd.LoanID]; exists && record.IsReturned() {
		return nil, nil
	}
	if state.ActiveLoanID == "" || state.ActiveLoanID != cmd.LoanID {
		return nil, ErrLoanNotActive
	}
	active := state.Loans[state.ActiveLoanID]
	if cmd.ReturnedAt.Before(active.CheckedOutAt) {
		return nil, ErrInvalidReturn
	}

	returned := eventsv1.LoanReturned{
		CopyID:     cmd.CopyID,
		LoanID:     cmd.LoanID,
		PatronID:   active.PatronID,
		ReturnedAt: formatEventTime(cmd.ReturnedAt),
	}
	if !cmd.ReturnedAt.After(active.DueAt) {
		return []Event{returned}, nil
	}

	daysOverdue := overdueDays(cmd.ReturnedAt, active.DueAt)
	returned.Overdue = true
	return []Event{
		returned,
		eventsv1.LateFeeAssessed{
			CopyID:      cmd.CopyID,
			LoanID:      cmd.LoanID,
			PatronID:    active.PatronID,
			DaysOverdue: daysOverdue,
			AmountCents: daysOverdue * lateFeePerDayCents,
			AssessedAt:  formatEventTime(cmd.ReturnedAt),
		},
	}, nil
}

func overdueDays(returnedAt, dueAt time.Time) int64 {
	delta := returnedAt.Sub(dueAt)
	if delta <= 0 {
		return 0
	}
	days := int64(delta / overdueDayWindow)
	if delta%overdueDayWindow != 0 {
		days++
	}
	if days < 1 {
		days = 1
	}
	return days
}
