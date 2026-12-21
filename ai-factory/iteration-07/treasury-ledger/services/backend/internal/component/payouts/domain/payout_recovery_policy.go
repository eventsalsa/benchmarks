package domain

// PayoutRecoveryPolicy translates a deferred payout into an automatic recovery retry.
func PayoutRecoveryPolicy(payoutID string) RetryPayout {
	return RetryPayout{
		PayoutID:    payoutID,
		RequestedBy: "policy:payout-recovery",
	}
}
