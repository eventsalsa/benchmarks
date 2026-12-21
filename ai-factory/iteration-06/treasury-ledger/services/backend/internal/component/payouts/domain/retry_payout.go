package domain

import eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"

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
	return []Event{eventsv1.PayoutQueued{
		PayoutID:    cmd.PayoutID,
		ExpenseID:   state.ExpenseID,
		EmployeeID:  state.EmployeeID,
		AmountCents: state.AmountCents,
		Currency:    state.Currency,
		QueuedAt:    cmd.QueuedAt,
	}}, nil
}
