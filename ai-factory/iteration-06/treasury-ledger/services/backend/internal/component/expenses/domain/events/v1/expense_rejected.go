package v1

// ExpenseRejected records that an approver rejected an expense.
type ExpenseRejected struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	Reason     string `json:"reason"`
	RejectedAt string `json:"rejected_at"`
}
