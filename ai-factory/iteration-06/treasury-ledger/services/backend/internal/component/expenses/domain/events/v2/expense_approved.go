package v2

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

// ExpenseApproved records that an approver approved an expense, including its cost center.
type ExpenseApproved struct {
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	ApproverID  string `json:"approver_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center"`
	ApprovedAt  string `json:"approved_at"`
}

// UpcastFrom lifts a historical v1 ExpenseApproved into the v2 schema.
func (ExpenseApproved) UpcastFrom(prev eventsv1.ExpenseApproved) ExpenseApproved {
	return ExpenseApproved{
		ExpenseID:   prev.ExpenseID,
		EmployeeID:  prev.EmployeeID,
		ApproverID:  prev.ApproverID,
		AmountCents: prev.AmountCents,
		Currency:    DefaultCurrency(prev.Currency),
		CostCenter:  DefaultCostCenter(""),
		ApprovedAt:  prev.ApprovedAt,
	}
}

// DefaultCurrency returns value trimmed, defaulting blank values to USD.
func DefaultCurrency(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "USD"
	}
	return trimmed
}

// DefaultCostCenter returns value trimmed, defaulting blank values to GENERAL.
func DefaultCostCenter(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "GENERAL"
	}
	return trimmed
}
