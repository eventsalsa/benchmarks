package v1

// PayoutFailed records a failed bank submission or failed payout callback.
type PayoutFailed struct {
	PayoutID    string `json:"payout_id"`
	FailureCode string `json:"failure_code"`
	Reason      string `json:"reason"`
	FailedAt    string `json:"failed_at"`
}
