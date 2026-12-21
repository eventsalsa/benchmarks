package commands

// SubmitExpense is the public command contract to submit a reimbursement expense.
type SubmitExpense struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	Title       string `json:"title"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}
