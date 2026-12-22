package domain

import (
	"strings"

	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
)

// ReceiptRequiredThresholdCents is the amount above which an approval requires a receipt ($100.00).
const ReceiptRequiredThresholdCents int64 = 10_000

// ApproveExpense approves a submitted expense.
type ApproveExpense struct {
	ExpenseID  string
	ApproverID string
	ApprovedAt string
	Currency   string
	CostCenter string
}

// DecideApproveExpense validates the command and emits ExpenseApproved.
func DecideApproveExpense(state Expense, cmd ApproveExpense) ([]any, error) {
	if strings.TrimSpace(cmd.ApproverID) == "" {
		return nil, ErrInvalidApprover
	}
	if state.Status == "" {
		return nil, ErrExpenseNotFound
	}
	if state.Status == ExpenseStatusApproved {
		if state.ApproverID == cmd.ApproverID {
			return nil, nil
		}
		return nil, ErrExpenseFinalized
	}
	if state.isFinalized() {
		return nil, ErrExpenseFinalized
	}
	if cmd.ApproverID == state.SubmitterID {
		return nil, ErrSelfApprovalForbidden
	}
	if state.AmountCents > ReceiptRequiredThresholdCents && len(state.Receipts) == 0 {
		return nil, ErrReceiptRequired
	}

	event := eventsv2.ExpenseApproved{
		ExpenseID:   state.ID,
		SubmitterID: state.SubmitterID,
		ApproverID:  cmd.ApproverID,
		AmountCents: state.AmountCents,
		Currency:    cmd.Currency,
		CostCenter:  cmd.CostCenter,
		ApprovedAt:  cmd.ApprovedAt,
	}
	return []any{event.WithDefaults()}, nil
}
