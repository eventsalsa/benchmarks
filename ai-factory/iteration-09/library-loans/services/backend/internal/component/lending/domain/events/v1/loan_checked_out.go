package v1

import "time"

// LoanCheckedOut records creation of an active loan.
type LoanCheckedOut struct {
	LoanID       string    `json:"loan_id"`
	CopyID       string    `json:"copy_id"`
	PatronID     string    `json:"patron_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}

func (LoanCheckedOut) isEvent() {}
