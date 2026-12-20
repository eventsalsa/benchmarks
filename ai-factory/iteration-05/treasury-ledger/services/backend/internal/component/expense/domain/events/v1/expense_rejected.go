package v1

import "time"

type ExpenseRejected struct {
	ExpenseID  string    `json:"expense_id"`
	ApproverID string    `json:"approver_id"`
	Reason     string    `json:"reason"`
	RejectedAt time.Time `json:"rejected_at"`
}
