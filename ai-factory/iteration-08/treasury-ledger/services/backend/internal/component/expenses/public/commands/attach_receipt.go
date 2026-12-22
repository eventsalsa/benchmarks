package commands

// AttachReceipt is the public v1 command contract for attaching a receipt.
type AttachReceipt struct {
	ExpenseID  string `json:"expense_id"`
	ReceiptID  string `json:"receipt_id"`
	StorageURI string `json:"storage_uri"`
	AttachedAt string `json:"attached_at"`
}
