package commands

type SubmitExpenseV1 struct {
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	Currency    string `json:"currency"`
	TotalCents  int64  `json:"total_cents"`
	Description string `json:"description"`
}
