package v1

import "time"

type PayoutSucceeded struct {
	ReimbursementID string    `json:"reimbursement_id"`
	ExpenseID       string    `json:"expense_id"`
	BankReference   string    `json:"bank_reference"`
	SettledAt       time.Time `json:"settled_at"`
}
