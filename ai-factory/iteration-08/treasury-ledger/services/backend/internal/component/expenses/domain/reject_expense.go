package domain

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
)

// RejectExpense rejects a submitted expense with a reason.
type RejectExpense struct {
	ExpenseID  string
	ApproverID string
	Reason     string
	RejectedAt string
}

// DecideRejectExpense validates the command and emits ExpenseRejected.
func DecideRejectExpense(state Expense, cmd RejectExpense) ([]any, error) {
	if strings.TrimSpace(cmd.ApproverID) == "" {
		return nil, ErrInvalidApprover
	}
	if strings.TrimSpace(cmd.Reason) == "" {
		return nil, ErrInvalidReason
	}
	if state.Status == "" {
		return nil, ErrExpenseNotFound
	}
	if state.Status == ExpenseStatusRejected {
		if state.ApproverID == cmd.ApproverID && state.RejectReason == cmd.Reason {
			return nil, nil
		}
		return nil, ErrExpenseFinalized
	}
	if state.Status == ExpenseStatusApproved {
		return nil, ErrExpenseFinalized
	}
	if cmd.ApproverID == state.SubmitterID {
		return nil, ErrSelfApprovalForbidden
	}

	return []any{eventsv1.ExpenseRejected{
		ExpenseID:  state.ID,
		ApproverID: cmd.ApproverID,
		Reason:     cmd.Reason,
		RejectedAt: cmd.RejectedAt,
	}}, nil
}
