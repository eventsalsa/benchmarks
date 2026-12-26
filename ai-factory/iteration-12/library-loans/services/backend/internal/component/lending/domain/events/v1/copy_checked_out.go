package events

import "time"

type CopyCheckedOut struct {
	LoanID       string    `json:"loan_id"`
	PatronID     string    `json:"patron_id"`
	CopyID       string    `json:"copy_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}
