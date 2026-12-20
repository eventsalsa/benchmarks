package queries

import (
	"errors"
	"time"
)

var ErrExpenseNotFound = errors.New("expense not found")

type GetExpenseV1 struct {
	ExpenseID string `json:"expense_id"`
}

type ExpenseSummaryV1 struct {
	ExpenseID       string     `json:"expense_id"`
	EmployeeID      string     `json:"employee_id"`
	Status          string     `json:"status"`
	Currency        string     `json:"currency"`
	Description     string     `json:"description"`
	TotalCents      int64      `json:"total_cents"`
	ApproverID      string     `json:"approver_id,omitempty"`
	ApprovedAt      *time.Time `json:"approved_at,omitempty"`
	CostCenter      string     `json:"cost_center,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
	RejectedAt      *time.Time `json:"rejected_at,omitempty"`
	Version         int64      `json:"version"`
}
