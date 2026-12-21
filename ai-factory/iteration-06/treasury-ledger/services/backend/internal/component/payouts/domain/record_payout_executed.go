package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

type RecordPayoutExecuted struct {
	PayoutID   string
	GatewayRef string
	ExecutedAt string
}

func DecideRecordPayoutExecuted(state Payout, cmd RecordPayoutExecuted) ([]Event, error) {
	if state.Status == "" {
		return nil, ErrPayoutNotFound
	}
	if strings.TrimSpace(cmd.GatewayRef) == "" {
		return nil, ErrGatewayRefRequired
	}
	switch state.Status {
	case StatusFailed:
		return nil, ErrPayoutAlreadyFailed
	case StatusExecuted:
		if state.GatewayRef == cmd.GatewayRef {
			return nil, nil
		}
		return nil, ErrPayoutAlreadyExecuted
	}
	return []Event{eventsv1.PayoutExecuted{
		PayoutID:   cmd.PayoutID,
		ExpenseID:  state.ExpenseID,
		GatewayRef: cmd.GatewayRef,
		ExecutedAt: cmd.ExecutedAt,
	}}, nil
}
