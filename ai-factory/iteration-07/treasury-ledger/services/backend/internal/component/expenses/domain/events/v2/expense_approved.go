package v2

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

// ExpenseApproved records manager approval of an expense including its cost center.
type ExpenseApproved struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	ApproverID  string `json:"approver_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center"`
}

// IsExpenseEvent marks ExpenseApproved v2 as an expense domain event.
func (ExpenseApproved) IsExpenseEvent() {}

// UpcastFrom converts a historical v1 ExpenseApproved event to v2, applying deterministic defaults.
func UpcastFrom(v1Event v1.ExpenseApproved) ExpenseApproved {
	currency := v1Event.Currency
	if strings.TrimSpace(currency) == "" {
		currency = "USD"
	}
	return ExpenseApproved{
		ExpenseID:   v1Event.ExpenseID,
		SubmitterID: v1Event.SubmitterID,
		ApproverID:  v1Event.ApproverID,
		AmountCents: v1Event.AmountCents,
		Currency:    currency,
		CostCenter:  "GENERAL",
	}
}
