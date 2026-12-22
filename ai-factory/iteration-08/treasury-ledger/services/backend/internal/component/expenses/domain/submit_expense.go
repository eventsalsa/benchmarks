package domain

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
)

// MaxExpenseAmountCents is the maximum allowed expense amount ($500,000.00).
const MaxExpenseAmountCents int64 = 50_000_000

// SubmitExpense registers a new expense or confirms an identical prior submission.
type SubmitExpense struct {
	ExpenseID   string
	SubmitterID string
	AmountCents int64
	Description string
	SubmittedAt string
}

// DecideSubmitExpense validates the command and emits ExpenseSubmitted.
func DecideSubmitExpense(state Expense, cmd SubmitExpense) ([]any, error) {
	if strings.TrimSpace(cmd.ExpenseID) == "" ||
		strings.TrimSpace(cmd.SubmitterID) == "" ||
		strings.TrimSpace(cmd.Description) == "" ||
		cmd.AmountCents <= 0 ||
		cmd.AmountCents > MaxExpenseAmountCents {
		return nil, ErrInvalidExpense
	}

	if state.isSubmitted() || state.isFinalized() {
		if state.SubmitterID == cmd.SubmitterID &&
			state.AmountCents == cmd.AmountCents &&
			state.Description == cmd.Description {
			return nil, nil
		}
		return nil, ErrExpenseAlreadyExists
	}

	return []any{eventsv1.ExpenseSubmitted{
		ExpenseID:   cmd.ExpenseID,
		SubmitterID: cmd.SubmitterID,
		AmountCents: cmd.AmountCents,
		Description: cmd.Description,
		SubmittedAt: cmd.SubmittedAt,
	}}, nil
}
