package commands

// AttachReceipt is the public command contract to attach a receipt to a submitted expense.
type AttachReceipt struct {
	ExpenseID  string `json:"expense_id"`
	ReceiptID  string `json:"receipt_id"`
	StorageKey string `json:"storage_key"`
}
