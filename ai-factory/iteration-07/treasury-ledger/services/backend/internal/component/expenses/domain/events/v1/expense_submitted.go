package v1

// ExpenseSubmitted records a newly submitted reimbursement expense.
type ExpenseSubmitted struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	Title       string `json:"title"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

// IsExpenseEvent marks ExpenseSubmitted as an expense domain event.
func (ExpenseSubmitted) IsExpenseEvent() {}
