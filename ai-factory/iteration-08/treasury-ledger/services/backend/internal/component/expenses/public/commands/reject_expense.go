package commands

// RejectExpense is the public v1 command contract for rejecting an expense.
type RejectExpense struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	Reason     string `json:"reason"`
	RejectedAt string `json:"rejected_at"`
}
