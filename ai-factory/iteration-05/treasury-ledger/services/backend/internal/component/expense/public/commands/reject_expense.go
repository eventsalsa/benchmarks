package commands

type RejectExpenseV1 struct {
	ExpenseID  string `json:"expense_id"`
	ApproverID string `json:"approver_id"`
	Reason     string `json:"reason"`
}
