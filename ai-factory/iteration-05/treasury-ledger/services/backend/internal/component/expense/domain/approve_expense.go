package domain

import (
	"strings"
	"time"

	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v2"
)

type ApproveExpense struct {
	ExpenseID  string
	ApproverID string
	CostCenter string
	ApprovedAt time.Time
}

func DecideApproveExpense(state State, cmd ApproveExpense) ([]any, error) {
	if !state.Exists() {
		return nil, ErrExpenseNotFound
	}
	if cmd.ApproverID == state.EmployeeID {
		return nil, ErrSelfApprovalForbidden
	}
	costCenter := strings.TrimSpace(cmd.CostCenter)
	if len(costCenter) < 1 || len(costCenter) > 64 {
		return nil, ErrInvalidCostCenter
	}
	if state.Status == StatusApproved {
		return nil, nil
	}
	if state.Status == StatusRejected {
		return nil, ErrExpenseAlreadyRejected
	}
	return []any{v2.ExpenseApproved{
		ExpenseID:  state.ID,
		EmployeeID: state.EmployeeID,
		ApproverID: cmd.ApproverID,
		Currency:   state.Currency,
		TotalCents: state.TotalCents,
		CostCenter: costCenter,
		ApprovedAt: cmd.ApprovedAt,
	}}, nil
}
