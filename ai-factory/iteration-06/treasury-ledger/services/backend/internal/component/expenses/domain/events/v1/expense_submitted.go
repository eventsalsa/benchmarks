package v1

// ExpenseSubmitted records that an employee submitted a new expense.
type ExpenseSubmitted struct {
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Description string `json:"description"`
	SubmittedAt string `json:"submitted_at"`
}
