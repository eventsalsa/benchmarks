package v2

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

// PayoutQueued records that a payout was queued for bank execution, including its cost center.
type PayoutQueued struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center"`
	QueuedAt    string `json:"queued_at"`
}

// UpcastFrom lifts a historical v1 PayoutQueued into the v2 schema.
func (PayoutQueued) UpcastFrom(prev eventsv1.PayoutQueued) PayoutQueued {
	return PayoutQueued{
		PayoutID:    prev.PayoutID,
		ExpenseID:   prev.ExpenseID,
		EmployeeID:  prev.EmployeeID,
		AmountCents: prev.AmountCents,
		Currency:    DefaultCurrency(prev.Currency),
		CostCenter:  DefaultCostCenter(""),
		QueuedAt:    prev.QueuedAt,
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
