package queries

import (
	"errors"
	"time"
)

var ErrReimbursementNotFound = errors.New("reimbursement not found")

type GetReimbursementV1 struct {
	ReimbursementID string `json:"reimbursement_id"`
}

type ReimbursementSummaryV1 struct {
	ReimbursementID string     `json:"reimbursement_id"`
	ExpenseID       string     `json:"expense_id"`
	EmployeeID      string     `json:"employee_id"`
	Currency        string     `json:"currency"`
	AmountCents     int64      `json:"amount_cents"`
	CostCenter      string     `json:"cost_center,omitempty"`
	Status          string     `json:"status"`
	BankReference   string     `json:"bank_reference,omitempty"`
	SettledAt       *time.Time `json:"settled_at,omitempty"`
	FailureReason   string     `json:"failure_reason,omitempty"`
	FailedAt        *time.Time `json:"failed_at,omitempty"`
	RequestedAt     *time.Time `json:"requested_at,omitempty"`
	Version         int64      `json:"version"`
}
