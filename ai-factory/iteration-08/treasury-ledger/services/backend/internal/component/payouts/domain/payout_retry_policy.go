package domain

import eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"

// PayoutRetryPolicyActor identifies policy-initiated payout retries.
const PayoutRetryPolicyActor = "PayoutRetryPolicy"

// PayoutRetryPolicy maps PayoutFailed events to RetryPayout commands.
type PayoutRetryPolicy struct{}

// OnPayoutFailed derives the RetryPayout command for the failed payout.
func (PayoutRetryPolicy) OnPayoutFailed(event eventsv1.PayoutFailed, retriedAt string) RetryPayout {
	return RetryPayout{
		PayoutID:    event.PayoutID,
		RequestedBy: PayoutRetryPolicyActor,
		RetriedAt:   retriedAt,
	}
}
