package v1

import "time"

type GetLoan struct {
	LoanID string
}

type LoanView struct {
	LoanID       string
	CopyID       string
	PatronID     string
	Status       string
	CheckedOutAt time.Time
	DueAt        time.Time
	ReturnedAt   *time.Time
	Condition    string
	OverdueDays  *int64
	LateFeeCents *int64
}
