package v1

import "time"

type ExpenseApproved struct {
	ExpenseID  string    `json:"expense_id"`
	EmployeeID string    `json:"employee_id"`
	ApproverID string    `json:"approver_id"`
	Currency   string    `json:"currency"`
	TotalCents int64     `json:"total_cents"`
	ApprovedAt time.Time `json:"approved_at"`
}
