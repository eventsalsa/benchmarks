package v2

import (
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

const DefaultCostCenter = "UNASSIGNED"

type ExpenseApproved struct {
	ExpenseID  string    `json:"expense_id"`
	EmployeeID string    `json:"employee_id"`
	ApproverID string    `json:"approver_id"`
	Currency   string    `json:"currency"`
	TotalCents int64     `json:"total_cents"`
	CostCenter string    `json:"cost_center"`
	ApprovedAt time.Time `json:"approved_at"`
}

// Upcast converts a historical v1 ExpenseApproved into the v2 schema.
func Upcast(e v1.ExpenseApproved) ExpenseApproved {
	return ExpenseApproved{
		ExpenseID:  e.ExpenseID,
		EmployeeID: e.EmployeeID,
		ApproverID: e.ApproverID,
		Currency:   e.Currency,
		TotalCents: e.TotalCents,
		CostCenter: DefaultCostCenter,
		ApprovedAt: e.ApprovedAt,
	}
}
