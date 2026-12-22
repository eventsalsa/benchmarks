package v1

// ExpenseSubmitted records a newly submitted employee expense.
type ExpenseSubmitted struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	AmountCents int64  `json:"amount_cents"`
	Description string `json:"description"`
	SubmittedAt string `json:"submitted_at"`
}
