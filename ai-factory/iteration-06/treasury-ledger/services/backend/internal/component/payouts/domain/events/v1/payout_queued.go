package v1

// PayoutQueued records that a payout was queued for bank execution.
type PayoutQueued struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	QueuedAt    string `json:"queued_at"`
}
