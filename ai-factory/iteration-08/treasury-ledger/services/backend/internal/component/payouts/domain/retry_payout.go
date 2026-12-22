package domain

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
)

// RetryPayout transitions a failed or retrying payout back into retrying.
type RetryPayout struct {
	PayoutID    string
	RequestedBy string
	RetriedAt   string
}

// DecideRetryPayout validates the command and emits PayoutRetried.
func DecideRetryPayout(state Payout, cmd RetryPayout) ([]any, error) {
	if strings.TrimSpace(cmd.RequestedBy) == "" {
		return nil, ErrInvalidPayout
	}
	if !state.exists() {
		return nil, ErrPayoutNotFound
	}
	if state.Status != PayoutStatusFailed && state.Status != PayoutStatusRetrying {
		return nil, ErrPayoutNotRetryable
	}
	if state.RetryCount >= MaxPayoutRetries {
		return nil, ErrRetryLimitExceeded
	}

	return []any{eventsv1.PayoutRetried{
		PayoutID:    state.ID,
		RetryCount:  state.RetryCount + 1,
		RequestedBy: cmd.RequestedBy,
		RetriedAt:   cmd.RetriedAt,
	}}, nil
}
