package domain

import (
	"fmt"
	"strings"

	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

// ApproveExpense is the domain command to approve an expense.
type ApproveExpense struct {
	ExpenseID  string
	ApproverID string
	CostCenter string
}

// DecideApproveExpense validates and decides the events emitted by ApproveExpense.
func DecideApproveExpense(state Expense, cmd ApproveExpense) ([]Event, error) {
	if state.Status == StatusNone {
		return nil, fmt.Errorf("%w: expense %s", ErrExpenseNotFound, cmd.ExpenseID)
	}
	if strings.TrimSpace(cmd.ApproverID) == "" {
		return nil, fmt.Errorf("%w: approver id is required", ErrInvalidApprover)
	}
	if cmd.ApproverID == state.SubmitterID {
		return nil, fmt.Errorf("%w: approver %s is the submitter", ErrSelfApprovalForbidden, cmd.ApproverID)
	}
	if state.Status == StatusApproved {
		if state.ApproverID == cmd.ApproverID {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: expense %s already approved by %s", ErrExpenseAlreadyDecided, cmd.ExpenseID, state.ApproverID)
	}
	if state.Status == StatusRejected {
		return nil, fmt.Errorf("%w: expense %s already rejected", ErrExpenseAlreadyDecided, cmd.ExpenseID)
	}

	costCenter := strings.TrimSpace(cmd.CostCenter)
	if costCenter == "" {
		costCenter = "GENERAL"
	}

	return []Event{eventsv2.ExpenseApproved{
		ExpenseID:   state.ExpenseID,
		SubmitterID: state.SubmitterID,
		ApproverID:  cmd.ApproverID,
		AmountCents: state.AmountCents,
		Currency:    state.Currency,
		CostCenter:  costCenter,
	}}, nil
}
