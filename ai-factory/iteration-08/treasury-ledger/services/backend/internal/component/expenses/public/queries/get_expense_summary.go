package queries

// GetExpenseSummary requests a single expense summary by identifier.
type GetExpenseSummary struct {
	ExpenseID string `json:"expense_id"`
}
