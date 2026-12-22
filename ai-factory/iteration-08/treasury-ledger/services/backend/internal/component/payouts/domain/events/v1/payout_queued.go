package v1

// PayoutQueued records a payout queued for bank submission.
type PayoutQueued struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	RecipientID string `json:"recipient_id"`
	AmountCents int64  `json:"amount_cents"`
	QueuedAt    string `json:"queued_at"`
}
