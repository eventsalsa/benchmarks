package domain

import (
	"fmt"
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

// RetryPayout is the domain command to retry a failed or deferred payout.
type RetryPayout struct {
	PayoutID    string
	RequestedBy string
}

// DecideRetryPayout validates and decides the events emitted by RetryPayout.
func DecideRetryPayout(state Payout, cmd RetryPayout) ([]Event, error) {
	if state.Status == StatusNone {
		return nil, fmt.Errorf("%w: payout %s", ErrPayoutNotFound, cmd.PayoutID)
	}
	if state.Status != StatusFailed && state.Status != StatusDeferred {
		return nil, fmt.Errorf("%w: payout %s is %s", ErrPayoutNotRetryable, cmd.PayoutID, state.Status)
	}
	if state.AttemptCount >= MaxAttempts {
		return nil, fmt.Errorf("%w: payout %s reached %d attempts", ErrMaxRetryAttemptsExceeded, cmd.PayoutID, state.AttemptCount)
	}

	return []Event{eventsv1.PayoutRetried{
		PayoutID:     state.PayoutID,
		ExpenseID:    state.ExpenseID,
		AttemptCount: state.AttemptCount + 1,
		RequestedBy:  strings.TrimSpace(cmd.RequestedBy),
	}}, nil
}
