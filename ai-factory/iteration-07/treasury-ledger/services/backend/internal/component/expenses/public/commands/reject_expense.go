package commands

// RejectExpense is the public command contract to reject an expense.
type RejectExpense struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	Reason     string `json:"reason"`
}
