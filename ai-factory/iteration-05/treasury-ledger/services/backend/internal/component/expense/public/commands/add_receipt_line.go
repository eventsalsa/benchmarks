package commands

type AddReceiptLineV1 struct {
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	LineID      string `json:"line_id"`
	Merchant    string `json:"merchant"`
	AmountCents int64  `json:"amount_cents"`
}
