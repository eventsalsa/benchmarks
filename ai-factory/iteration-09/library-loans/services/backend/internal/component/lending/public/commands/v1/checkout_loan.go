package v1

import "time"

// CheckOutLoan is the public v1 command contract for checking out a copy.
type CheckOutLoan struct {
	LoanID       string
	CopyID       string
	PatronID     string
	CheckedOutAt time.Time
	DueAt        time.Time
}
