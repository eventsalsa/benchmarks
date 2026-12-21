package commands

// QueuePayout is the public command contract to queue a payout.
type QueuePayout struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center,omitempty"`
}
