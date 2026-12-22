package commands

// ApproveExpense is the public v1 command contract for approving an expense.
type ApproveExpense struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	ApprovedAt string `json:"approved_at"`
	Currency   string `json:"currency,omitempty"`
	CostCenter string `json:"cost_center,omitempty"`
}
