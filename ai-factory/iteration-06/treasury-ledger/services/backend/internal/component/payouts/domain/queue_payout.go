package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

type QueuePayout struct {
	PayoutID    string
	ExpenseID   string
	EmployeeID  string
	AmountCents int64
	Currency    string
	QueuedAt    string
}

func DecideQueuePayout(state Payout, cmd QueuePayout) ([]Event, error) {
	if strings.TrimSpace(cmd.PayoutID) == "" {
		return nil, ErrInvalidPayoutID
	}
	if strings.TrimSpace(cmd.ExpenseID) == "" {
		return nil, ErrInvalidExpenseID
	}
	if strings.TrimSpace(cmd.EmployeeID) == "" {
		return nil, ErrInvalidEmployeeID
	}
	if cmd.AmountCents <= 0 {
		return nil, ErrAmountMustBePositive
	}
	if !IsSupportedCurrency(cmd.Currency) {
		return nil, ErrUnsupportedCurrency
	}
	if state.Status != "" {
		return nil, nil
	}
	return []Event{eventsv1.PayoutQueued{
		PayoutID:    cmd.PayoutID,
		ExpenseID:   cmd.ExpenseID,
		EmployeeID:  cmd.EmployeeID,
		AmountCents: cmd.AmountCents,
		Currency:    cmd.Currency,
		QueuedAt:    cmd.QueuedAt,
	}}, nil
}
