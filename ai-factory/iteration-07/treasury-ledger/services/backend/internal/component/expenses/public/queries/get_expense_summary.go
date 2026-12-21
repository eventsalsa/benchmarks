package queries

import "time"

// ExpenseSummary is the presentation read model row for an expense.
type ExpenseSummary struct {
	UpdatedAt       time.Time `json:"updated_at"`
	ExpenseID       string    `json:"expense_id"`
	SubmitterID     string    `json:"submitter_id"`
	Title           string    `json:"title"`
	Currency        string    `json:"currency"`
	CostCenter      string    `json:"cost_center"`
	Status          string    `json:"status"`
	ApproverID      string    `json:"approver_id"`
	RejectionReason string    `json:"rejection_reason"`
	AmountCents     int64     `json:"amount_cents"`
	ReceiptCount    int64     `json:"receipt_count"`
	Version         int64     `json:"version"`
}

// GetExpenseSummary retrieves one expense summary by id.
type GetExpenseSummary struct {
	ExpenseID string `json:"expense_id"`
}
