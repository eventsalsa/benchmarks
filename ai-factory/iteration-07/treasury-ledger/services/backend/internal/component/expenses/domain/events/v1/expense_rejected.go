package v1

// ExpenseRejected records manager rejection of an expense.
type ExpenseRejected struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	Reason     string `json:"reason"`
}

// IsExpenseEvent marks ExpenseRejected as an expense domain event.
func (ExpenseRejected) IsExpenseEvent() {}
