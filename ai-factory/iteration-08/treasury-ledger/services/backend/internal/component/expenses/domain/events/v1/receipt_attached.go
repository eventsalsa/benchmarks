package v1

// ReceiptAttached records a receipt attached to a submitted expense.
type ReceiptAttached struct {
	ExpenseID  string `json:"expense_id"`
	ReceiptID  string `json:"receipt_id"`
	StorageURI string `json:"storage_uri"`
	AttachedAt string `json:"attached_at"`
}
