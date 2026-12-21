package domain

import (
	"fmt"
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

// FailPayout is the domain command to mark a payout failed.
type FailPayout struct {
	PayoutID string
	Reason   string
}

// DecideFailPayout validates and decides the events emitted by FailPayout.
func DecideFailPayout(state Payout, cmd FailPayout) ([]Event, error) {
	if state.Status == StatusNone {
		return nil, fmt.Errorf("%w: payout %s", ErrPayoutNotFound, cmd.PayoutID)
	}
	if strings.TrimSpace(cmd.Reason) == "" {
		return nil, fmt.Errorf("%w: failure reason is required", ErrInvalidFailureReason)
	}
	if state.Status == StatusSettled {
		return nil, fmt.Errorf("%w: payout %s is settled", ErrPayoutAlreadyTerminal, cmd.PayoutID)
	}
	if state.Status == StatusFailed {
		if state.FailureReason == cmd.Reason {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: payout %s failed for %q", ErrPayoutAlreadyTerminal, cmd.PayoutID, state.FailureReason)
	}

	return []Event{eventsv1.PayoutFailed{
		PayoutID:  state.PayoutID,
		ExpenseID: state.ExpenseID,
		Reason:    cmd.Reason,
	}}, nil
}
