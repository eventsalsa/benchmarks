package v1

import "time"

// ReturnAuditRecorded records the mandatory audit entry for a returned loan.
type ReturnAuditRecorded struct {
	LoanID       string    `json:"loan_id"`
	CopyID       string    `json:"copy_id"`
	PatronID     string    `json:"patron_id"`
	ReturnedAt   time.Time `json:"returned_at"`
	Condition    string    `json:"condition"`
	OverdueDays  int64     `json:"overdue_days"`
	LateFeeCents int64     `json:"late_fee_cents"`
}

func (ReturnAuditRecorded) isEvent() {}
