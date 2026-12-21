package v1

// ExpenseReceiptAttached records that a receipt was attached to an expense.
type ExpenseReceiptAttached struct {
	ExpenseID  string `json:"expense_id"`
	ReceiptID  string `json:"receipt_id"`
	Filename   string `json:"filename"`
	AttachedAt string `json:"attached_at"`
}
