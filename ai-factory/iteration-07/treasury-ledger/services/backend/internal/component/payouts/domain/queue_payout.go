package domain

import (
	"fmt"
	"strings"

	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/shared"
)

// QueuePayout is the domain command to queue a payout.
type QueuePayout struct {
	PayoutID    string
	ExpenseID   string
	SubmitterID string
	AmountCents int64
	Currency    string
	CostCenter  string
}

// DecideQueuePayout validates and decides the events emitted by QueuePayout.
func DecideQueuePayout(state Payout, cmd QueuePayout) ([]Event, error) {
	if strings.TrimSpace(cmd.PayoutID) == "" ||
		strings.TrimSpace(cmd.ExpenseID) == "" ||
		strings.TrimSpace(cmd.SubmitterID) == "" ||
		cmd.AmountCents <= 0 ||
		!shared.ValidCurrencyCode(cmd.Currency) {
		return nil, fmt.Errorf("%w: invalid queue attributes", ErrInvalidPayout)
	}

	costCenter := strings.TrimSpace(cmd.CostCenter)
	if costCenter == "" {
		costCenter = "GENERAL"
	}

	if state.Status != StatusNone {
		same := state.ExpenseID == cmd.ExpenseID &&
			state.SubmitterID == cmd.SubmitterID &&
			state.AmountCents == cmd.AmountCents &&
			state.Currency == cmd.Currency &&
			state.CostCenter == costCenter
		if same {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: payout %s already exists with conflicting attributes", ErrInvalidPayout, cmd.PayoutID)
	}

	return []Event{eventsv2.PayoutQueued{
		PayoutID:    cmd.PayoutID,
		ExpenseID:   cmd.ExpenseID,
		SubmitterID: cmd.SubmitterID,
		AmountCents: cmd.AmountCents,
		Currency:    cmd.Currency,
		CostCenter:  costCenter,
	}}, nil
}
