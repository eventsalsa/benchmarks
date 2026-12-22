package v1

// ExpenseRejected records a manager rejection of a submitted expense.
type ExpenseRejected struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	Reason     string `json:"reason"`
	RejectedAt string `json:"rejected_at"`
}
