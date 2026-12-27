package domain

import "time"

// LoanReturnedNotice is the ACL-translated notice from lending.integration.loan_returned.v1.
type LoanReturnedNotice struct {
	LoanID      string
	PatronID    string
	CopyID      string
	OverdueDays int64
	ReturnedAt  time.Time
}

// DecideLateFeePolicy emits AssessLateFee strictly when overdue_days > 0.
func DecideLateFeePolicy(n LoanReturnedNotice, fineID string) *AssessLateFee {
	if n.OverdueDays <= 0 {
		return nil
	}
	return &AssessLateFee{
		FineID:      fineID,
		LoanID:      n.LoanID,
		PatronID:    n.PatronID,
		CopyID:      n.CopyID,
		OverdueDays: n.OverdueDays,
		AssessedAt:  n.ReturnedAt.UTC(),
	}
}
