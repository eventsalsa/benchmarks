package v1

// ExpenseApproved records that an approver approved an expense.
type ExpenseApproved struct {
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	ApproverID  string `json:"approver_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	ApprovedAt  string `json:"approved_at"`
}
