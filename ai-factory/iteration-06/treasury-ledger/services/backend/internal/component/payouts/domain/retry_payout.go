package domain

import eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"

type RetryPayout struct {
	PayoutID string
	QueuedAt string
}

func DecideRetryPayout(state Payout, cmd RetryPayout) ([]Event, error) {
	if state.Status == "" {
		return nil, ErrPayoutNotFound
	}
	if state.Status != StatusFailed {
		return nil, nil
	}
	return []Event{eventsv2.PayoutQueued{
		PayoutID:    cmd.PayoutID,
		ExpenseID:   state.ExpenseID,
		EmployeeID:  state.EmployeeID,
		AmountCents: state.AmountCents,
		Currency:    eventsv2.DefaultCurrency(state.Currency),
		CostCenter:  eventsv2.DefaultCostCenter(state.CostCenter),
		QueuedAt:    cmd.QueuedAt,
	}}, nil
}
