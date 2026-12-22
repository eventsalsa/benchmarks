package v1

// PayoutRetried records a payout transitioning to retrying.
type PayoutRetried struct {
	PayoutID    string `json:"payout_id"`
	RetryCount  int64  `json:"retry_count"`
	RequestedBy string `json:"requested_by"`
	RetriedAt   string `json:"retried_at"`
}
