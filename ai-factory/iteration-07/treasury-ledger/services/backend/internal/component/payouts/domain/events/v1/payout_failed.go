package v1

// PayoutFailed records a terminal or retryable payout failure.
type PayoutFailed struct {
	PayoutID  string `json:"payout_id"`
	ExpenseID string `json:"expense_id"`
	Reason    string `json:"reason"`
}

// IsPayoutEvent marks PayoutFailed as a payout domain event.
func (PayoutFailed) IsPayoutEvent() {}
