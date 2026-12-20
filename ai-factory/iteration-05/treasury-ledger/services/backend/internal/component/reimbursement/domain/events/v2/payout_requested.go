package v2

import (
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
)

const DefaultCostCenter = "UNASSIGNED"

type PayoutRequested struct {
	ReimbursementID string    `json:"reimbursement_id"`
	ExpenseID       string    `json:"expense_id"`
	EmployeeID      string    `json:"employee_id"`
	Currency        string    `json:"currency"`
	AmountCents     int64     `json:"amount_cents"`
	CostCenter      string    `json:"cost_center"`
	RequestedAt     time.Time `json:"requested_at"`
}

// Upcast converts a historical v1 PayoutRequested into the v2 schema.
func Upcast(e v1.PayoutRequested) PayoutRequested {
	return PayoutRequested{
		ReimbursementID: e.ReimbursementID,
		ExpenseID:       e.ExpenseID,
		EmployeeID:      e.EmployeeID,
		Currency:        e.Currency,
		AmountCents:     e.AmountCents,
		CostCenter:      DefaultCostCenter,
		RequestedAt:     e.RequestedAt,
	}
}
