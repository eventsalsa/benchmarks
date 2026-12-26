package v1

import "time"

type LoanOpened struct {
	LoanID     string    `json:"loan_id"`
	CopyID     string    `json:"copy_id"`
	PatronID   string    `json:"patron_id"`
	BorrowedAt time.Time `json:"borrowed_at"`
	DueAt      time.Time `json:"due_at"`
}
