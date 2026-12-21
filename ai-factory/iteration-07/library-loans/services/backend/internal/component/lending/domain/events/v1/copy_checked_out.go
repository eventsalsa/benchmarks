package v1

// CopyCheckedOut records that an available copy was loaned to a patron.
type CopyCheckedOut struct {
	CopyID       string `json:"copy_id"`
	LoanID       string `json:"loan_id"`
	PatronID     string `json:"patron_id"`
	CheckedOutAt string `json:"checked_out_at"`
	DueAt        string `json:"due_at"`
}

// EventName returns the canonical event name.
func (CopyCheckedOut) EventName() string { return "CopyCheckedOut" }
