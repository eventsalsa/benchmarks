package commands

// RetryPayout is the public v1 command contract for retrying a payout.
type RetryPayout struct {
	PayoutID    string `json:"payout_id"`
	RequestedBy string `json:"requested_by"`
	RetriedAt   string `json:"retried_at"`
}
