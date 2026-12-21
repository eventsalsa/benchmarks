package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

type RejectExpense struct {
	ExpenseID  string
	ApproverID string
	Reason     string
	RejectedAt string
}

func DecideRejectExpense(state Expense, cmd RejectExpense) ([]Event, error) {
	if state.Status == "" {
		return nil, ErrExpenseNotFound
	}
	if strings.TrimSpace(cmd.ApproverID) == "" {
		return nil, ErrInvalidApproverID
	}
	if strings.TrimSpace(cmd.Reason) == "" {
		return nil, ErrRejectionReasonRequired
	}
	if cmd.ApproverID == state.EmployeeID {
		return nil, ErrSelfApprovalForbidden
	}
	switch state.Status {
	case StatusApproved:
		return nil, ErrExpenseAlreadyApproved
	case StatusRejected:
		if state.ApproverID == cmd.ApproverID {
			return nil, nil
		}
		return nil, ErrExpenseAlreadyRejected
	}
	return []Event{eventsv1.ExpenseRejected{
		ExpenseID:  cmd.ExpenseID,
		ApproverID: cmd.ApproverID,
		Reason:     cmd.Reason,
		RejectedAt: cmd.RejectedAt,
	}}, nil
}
