package commands

import "time"

type CheckoutCopy struct {
	CopyID       string    `json:"copy_id"`
	LoanID       string    `json:"loan_id"`
	PatronID     string    `json:"patron_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}
