package v1

import "time"

// CopyMarkedOnLoan records a copy transitioning from available to on_loan.
type CopyMarkedOnLoan struct {
	CopyID   string    `json:"copy_id"`
	LoanID   string    `json:"loan_id"`
	MarkedAt time.Time `json:"marked_at"`
}

func (CopyMarkedOnLoan) isEvent() {}
