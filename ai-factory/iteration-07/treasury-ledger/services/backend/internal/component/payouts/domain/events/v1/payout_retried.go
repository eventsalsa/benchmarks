package v1

// PayoutRetried records a payout retry attempt.
type PayoutRetried struct {
	PayoutID     string `json:"payout_id"`
	ExpenseID    string `json:"expense_id"`
	AttemptCount int64  `json:"attempt_count"`
	RequestedBy  string `json:"requested_by"`
}

// IsPayoutEvent marks PayoutRetried as a payout domain event.
func (PayoutRetried) IsPayoutEvent() {}
