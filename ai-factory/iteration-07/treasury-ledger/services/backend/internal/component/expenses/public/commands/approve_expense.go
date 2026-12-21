package commands

// ApproveExpense is the public command contract to approve an expense.
type ApproveExpense struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	CostCenter string `json:"cost_center,omitempty"`
}
