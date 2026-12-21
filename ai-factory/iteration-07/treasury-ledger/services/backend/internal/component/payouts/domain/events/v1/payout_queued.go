package v1

// PayoutQueued records a payout queued for bank transfer.
type PayoutQueued struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

// IsPayoutEvent marks PayoutQueued as a payout domain event.
func (PayoutQueued) IsPayoutEvent() {}
