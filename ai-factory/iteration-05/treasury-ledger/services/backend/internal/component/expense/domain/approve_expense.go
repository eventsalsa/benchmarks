package domain

import (
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

type ApproveExpense struct {
	ExpenseID  string
	ApproverID string
	ApprovedAt time.Time
}

func DecideApproveExpense(state State, cmd ApproveExpense) ([]any, error) {
	if !state.Exists() {
		return nil, ErrExpenseNotFound
	}
	if cmd.ApproverID == state.EmployeeID {
		return nil, ErrSelfApprovalForbidden
	}
	if state.Status == StatusApproved {
		return nil, nil
	}
	if state.Status == StatusRejected {
		return nil, ErrExpenseAlreadyRejected
	}
	return []any{v1.ExpenseApproved{
		ExpenseID:  state.ID,
		EmployeeID: state.EmployeeID,
		ApproverID: cmd.ApproverID,
		Currency:   state.Currency,
		TotalCents: state.TotalCents,
		ApprovedAt: cmd.ApprovedAt,
	}}, nil
}
