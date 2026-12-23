package v1

import "time"

// LoanReturned records an accepted loan return and its calculated overdue outcome.
type LoanReturned struct {
	LoanID       string    `json:"loan_id"`
	CopyID       string    `json:"copy_id"`
	PatronID     string    `json:"patron_id"`
	DueAt        time.Time `json:"due_at"`
	ReturnedAt   time.Time `json:"returned_at"`
	Condition    string    `json:"condition"`
	OverdueDays  int64     `json:"overdue_days"`
	LateFeeCents int64     `json:"late_fee_cents"`
}

func (LoanReturned) isEvent() {}
