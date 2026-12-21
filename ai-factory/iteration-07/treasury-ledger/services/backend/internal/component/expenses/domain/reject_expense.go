package domain

import (
	"fmt"
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

// RejectExpense is the domain command to reject an expense.
type RejectExpense struct {
	ExpenseID  string
	ApproverID string
	Reason     string
}

// DecideRejectExpense validates and decides the events emitted by RejectExpense.
func DecideRejectExpense(state Expense, cmd RejectExpense) ([]Event, error) {
	if state.Status == StatusNone {
		return nil, fmt.Errorf("%w: expense %s", ErrExpenseNotFound, cmd.ExpenseID)
	}
	if strings.TrimSpace(cmd.ApproverID) == "" {
		return nil, fmt.Errorf("%w: approver id is required", ErrInvalidApprover)
	}
	if cmd.ApproverID == state.SubmitterID {
		return nil, fmt.Errorf("%w: approver %s is the submitter", ErrSelfApprovalForbidden, cmd.ApproverID)
	}
	if strings.TrimSpace(cmd.Reason) == "" {
		return nil, fmt.Errorf("%w: rejection reason is required", ErrMissingRejectionReason)
	}
	if state.Status == StatusApproved {
		return nil, fmt.Errorf("%w: expense %s already approved", ErrExpenseAlreadyDecided, cmd.ExpenseID)
	}
	if state.Status == StatusRejected {
		if state.ApproverID == cmd.ApproverID && state.RejectionReason == cmd.Reason {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: expense %s already rejected by %s", ErrExpenseAlreadyDecided, cmd.ExpenseID, state.ApproverID)
	}

	return []Event{eventsv1.ExpenseRejected{
		ExpenseID:  state.ExpenseID,
		ApproverID: cmd.ApproverID,
		Reason:     cmd.Reason,
	}}, nil
}
