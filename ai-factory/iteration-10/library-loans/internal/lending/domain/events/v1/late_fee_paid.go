package v1

import "time"

type LateFeePaid struct {
	LateFeeID string    `json:"late_fee_id"`
	LoanID    string    `json:"loan_id"`
	PaidAt    time.Time `json:"paid_at"`
}
