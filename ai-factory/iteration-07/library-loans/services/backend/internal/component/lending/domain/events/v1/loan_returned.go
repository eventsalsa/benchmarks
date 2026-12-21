package v1

// LoanReturned records that a checked-out copy was returned to the library.
type LoanReturned struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	PatronID   string `json:"patron_id"`
	ReturnedAt string `json:"returned_at"`
	DueAt      string `json:"due_at"`
	LateDays   int64  `json:"late_days"`
}

// EventName returns the canonical event name.
func (LoanReturned) EventName() string { return "LoanReturned" }
