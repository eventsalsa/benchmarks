package commands

type ApproveExpenseV1 struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	CostCenter string `json:"cost_center,omitempty"`
}
