package v1

import "time"

type PayoutFailed struct {
	ReimbursementID string    `json:"reimbursement_id"`
	ExpenseID       string    `json:"expense_id"`
	FailureReason   string    `json:"failure_reason"`
	FailedAt        time.Time `json:"failed_at"`
}
