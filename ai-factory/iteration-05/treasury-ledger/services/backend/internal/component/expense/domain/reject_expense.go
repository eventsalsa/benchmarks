package domain

import (
	"strings"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

type RejectExpense struct {
	ExpenseID  string
	ApproverID string
	Reason     string
	RejectedAt time.Time
}

func DecideRejectExpense(state State, cmd RejectExpense) ([]any, error) {
	if !state.Exists() {
		return nil, ErrExpenseNotFound
	}
	if cmd.ApproverID == state.EmployeeID {
		return nil, ErrSelfRejectionForbidden
	}
	reason := strings.TrimSpace(cmd.Reason)
	if len(reason) < 1 || len(reason) > 200 {
		return nil, ErrEmptyReason
	}
	if state.Status == StatusRejected {
		return nil, nil
	}
	if state.Status == StatusApproved {
		return nil, ErrExpenseAlreadyApproved
	}
	return []any{v1.ExpenseRejected{
		ExpenseID:  state.ID,
		ApproverID: cmd.ApproverID,
		Reason:     reason,
		RejectedAt: cmd.RejectedAt,
	}}, nil
}
