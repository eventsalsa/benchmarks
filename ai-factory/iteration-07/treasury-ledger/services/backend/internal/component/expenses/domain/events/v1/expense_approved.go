package v1

// ExpenseApproved records manager approval of an expense.
type ExpenseApproved struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	ApproverID  string `json:"approver_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

// IsExpenseEvent marks ExpenseApproved as an expense domain event.
func (ExpenseApproved) IsExpenseEvent() {}
