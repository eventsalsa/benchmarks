package commands

// SubmitExpense is the public v1 command contract for submitting an expense.
type SubmitExpense struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	AmountCents int64  `json:"amount_cents"`
	Description string `json:"description"`
	SubmittedAt string `json:"submitted_at"`
}
