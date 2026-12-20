package v1

import "time"

type PayoutRequested struct {
	ReimbursementID string    `json:"reimbursement_id"`
	ExpenseID       string    `json:"expense_id"`
	EmployeeID      string    `json:"employee_id"`
	Currency        string    `json:"currency"`
	AmountCents     int64     `json:"amount_cents"`
	RequestedAt     time.Time `json:"requested_at"`
}
