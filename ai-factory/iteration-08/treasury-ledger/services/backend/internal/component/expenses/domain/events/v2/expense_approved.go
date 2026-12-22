package v2

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
)

const (
	DefaultCurrency   = "USD"
	DefaultCostCenter = "GENERAL"
)

// ExpenseApproved records a manager approval of a submitted expense.
type ExpenseApproved struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	ApproverID  string `json:"approver_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center"`
	ApprovedAt  string `json:"approved_at"`
}

// UpcastFrom lifts a historical v1 ExpenseApproved into v2, defaulting the new v2 fields.
func (ExpenseApproved) UpcastFrom(prev eventsv1.ExpenseApproved) (ExpenseApproved, error) {
	return ExpenseApproved{
		ExpenseID:   prev.ExpenseID,
		SubmitterID: prev.SubmitterID,
		ApproverID:  prev.ApproverID,
		AmountCents: prev.AmountCents,
		Currency:    DefaultCurrency,
		CostCenter:  DefaultCostCenter,
		ApprovedAt:  prev.ApprovedAt,
	}, nil
}

// WithDefaults fills blank Currency and CostCenter with their contract defaults.
func (e ExpenseApproved) WithDefaults() ExpenseApproved {
	if strings.TrimSpace(e.Currency) == "" {
		e.Currency = DefaultCurrency
	}
	if strings.TrimSpace(e.CostCenter) == "" {
		e.CostCenter = DefaultCostCenter
	}
	return e
}
