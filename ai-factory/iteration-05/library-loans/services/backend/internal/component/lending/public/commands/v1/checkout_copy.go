package v1

// CheckoutCopy checks out an available copy to a patron.
type CheckoutCopy struct {
	CopyID       string `json:"copy_id"`
	LoanID       string `json:"loan_id"`
	PatronID     string `json:"patron_id"`
	CheckedOutAt string `json:"checked_out_at"`
	DueAt        string `json:"due_at"`
}
