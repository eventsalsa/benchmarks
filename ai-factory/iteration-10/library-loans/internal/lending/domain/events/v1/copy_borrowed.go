package v1

import "time"

type CopyBorrowed struct {
	CopyID     string    `json:"copy_id"`
	LoanID     string    `json:"loan_id"`
	BorrowedAt time.Time `json:"borrowed_at"`
}
