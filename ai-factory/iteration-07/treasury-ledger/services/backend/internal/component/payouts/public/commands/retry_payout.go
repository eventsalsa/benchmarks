package commands

// RetryPayout is the public command contract to retry a failed or deferred payout.
type RetryPayout struct {
	PayoutID    string `json:"payout_id"`
	RequestedBy string `json:"requested_by"`
}
