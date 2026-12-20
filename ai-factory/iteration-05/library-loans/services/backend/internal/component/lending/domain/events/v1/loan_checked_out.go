package v1

// LoanCheckedOut records that an available copy was checked out to a patron.
type LoanCheckedOut struct {
	CopyID       string `json:"copy_id"`
	LoanID       string `json:"loan_id"`
	PatronID     string `json:"patron_id"`
	CheckedOutAt string `json:"checked_out_at"`
	DueAt        string `json:"due_at"`
}

func (LoanCheckedOut) EventName() string { return "LoanCheckedOut" }
