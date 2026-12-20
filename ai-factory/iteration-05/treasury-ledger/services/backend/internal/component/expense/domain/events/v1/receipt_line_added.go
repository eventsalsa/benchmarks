package v1

type ReceiptLineAdded struct {
	ExpenseID   string `json:"expense_id"`
	LineID      string `json:"line_id"`
	Merchant    string `json:"merchant"`
	AmountCents int64  `json:"amount_cents"`
}
