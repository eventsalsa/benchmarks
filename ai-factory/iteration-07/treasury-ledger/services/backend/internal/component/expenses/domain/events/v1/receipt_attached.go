package v1

// ReceiptAttached records a receipt attached to a submitted expense.
type ReceiptAttached struct {
	ExpenseID  string `json:"expense_id"`
	ReceiptID  string `json:"receipt_id"`
	StorageKey string `json:"storage_key"`
}

// IsExpenseEvent marks ReceiptAttached as an expense domain event.
func (ReceiptAttached) IsExpenseEvent() {}
