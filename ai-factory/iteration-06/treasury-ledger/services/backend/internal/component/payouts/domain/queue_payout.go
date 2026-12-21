package domain

import (
	"strings"

	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

type QueuePayout struct {
	PayoutID    string
	ExpenseID   string
	EmployeeID  string
	AmountCents int64
	Currency    string
	CostCenter  string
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
	return []Event{eventsv2.PayoutQueued{
		PayoutID:    cmd.PayoutID,
		ExpenseID:   cmd.ExpenseID,
		EmployeeID:  cmd.EmployeeID,
		AmountCents: cmd.AmountCents,
		Currency:    cmd.Currency,
		CostCenter:  eventsv2.DefaultCostCenter(cmd.CostCenter),
		QueuedAt:    cmd.QueuedAt,
	}}, nil
}
