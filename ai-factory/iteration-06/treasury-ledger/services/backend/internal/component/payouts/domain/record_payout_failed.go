package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

type RecordPayoutFailed struct {
	PayoutID string
	Reason   string
	FailedAt string
}

func DecideRecordPayoutFailed(state Payout, cmd RecordPayoutFailed) ([]Event, error) {
	if state.Status == "" {
		return nil, ErrPayoutNotFound
	}
	if strings.TrimSpace(cmd.Reason) == "" {
		return nil, ErrFailureReasonRequired
	}
	switch state.Status {
	case StatusExecuted:
		return nil, ErrPayoutAlreadyExecuted
	case StatusFailed:
		if state.FailureReason == cmd.Reason {
			return nil, nil
		}
		return nil, ErrPayoutAlreadyFailed
	}
	return []Event{eventsv1.PayoutFailed{
		PayoutID:  cmd.PayoutID,
		ExpenseID: state.ExpenseID,
		Reason:    cmd.Reason,
		FailedAt:  cmd.FailedAt,
	}}, nil
}
