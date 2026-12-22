package queries

// ExpenseSummary is the presentation read model for an expense.
type ExpenseSummary struct {
	ExpenseID   string   `json:"expense_id"`
	SubmitterID string   `json:"submitter_id"`
	AmountCents int64    `json:"amount_cents"`
	Description string   `json:"description"`
	Status      string   `json:"status"`
	ApproverID  string   `json:"approver_id"`
	Reason      string   `json:"reason"`
	ReceiptIDs  []string `json:"receipt_ids"`
}
