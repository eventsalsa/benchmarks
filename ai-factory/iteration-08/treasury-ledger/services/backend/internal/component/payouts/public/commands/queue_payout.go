package commands

// QueuePayout is the public v1 command contract for queueing a payout.
type QueuePayout struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	RecipientID string `json:"recipient_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency,omitempty"`
	CostCenter  string `json:"cost_center,omitempty"`
	QueuedAt    string `json:"queued_at"`
}
