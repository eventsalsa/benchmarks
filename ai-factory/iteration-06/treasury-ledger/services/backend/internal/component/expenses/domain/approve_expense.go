package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

type ApproveExpense struct {
	ExpenseID  string
	ApproverID string
	ApprovedAt string
}

func DecideApproveExpense(state Expense, cmd ApproveExpense) ([]Event, error) {
	if state.Status == "" {
		return nil, ErrExpenseNotFound
	}
	if strings.TrimSpace(cmd.ApproverID) == "" {
		return nil, ErrInvalidApproverID
	}
	if cmd.ApproverID == state.EmployeeID {
		return nil, ErrSelfApprovalForbidden
	}
	switch state.Status {
	case StatusRejected:
		return nil, ErrExpenseAlreadyRejected
	case StatusApproved:
		if state.ApproverID == cmd.ApproverID {
			return nil, nil
		}
		return nil, ErrExpenseAlreadyApproved
	}
	return []Event{eventsv1.ExpenseApproved{
		ExpenseID:   cmd.ExpenseID,
		EmployeeID:  state.EmployeeID,
		ApproverID:  cmd.ApproverID,
		AmountCents: state.AmountCents,
		Currency:    state.Currency,
		ApprovedAt:  cmd.ApprovedAt,
	}}, nil
}
