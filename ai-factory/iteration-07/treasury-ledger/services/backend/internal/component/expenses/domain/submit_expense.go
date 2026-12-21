package domain

import (
	"fmt"
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/shared"
)

// SubmitExpense is the domain command to submit an expense.
type SubmitExpense struct {
	ExpenseID   string
	SubmitterID string
	Title       string
	AmountCents int64
	Currency    string
}

// DecideSubmitExpense validates and decides the events emitted by SubmitExpense.
func DecideSubmitExpense(state Expense, cmd SubmitExpense) ([]Event, error) {
	if strings.TrimSpace(cmd.ExpenseID) == "" ||
		strings.TrimSpace(cmd.SubmitterID) == "" ||
		strings.TrimSpace(cmd.Title) == "" ||
		cmd.AmountCents <= 0 ||
		!shared.ValidCurrencyCode(cmd.Currency) {
		return nil, fmt.Errorf("%w: invalid submission attributes", ErrInvalidExpense)
	}

	if state.Status != StatusNone {
		same := state.SubmitterID == cmd.SubmitterID &&
			state.Title == cmd.Title &&
			state.AmountCents == cmd.AmountCents &&
			state.Currency == cmd.Currency
		if same {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: expense %s", ErrExpenseAlreadyExists, cmd.ExpenseID)
	}

	return []Event{eventsv1.ExpenseSubmitted{
		ExpenseID:   cmd.ExpenseID,
		SubmitterID: cmd.SubmitterID,
		Title:       cmd.Title,
		AmountCents: cmd.AmountCents,
		Currency:    cmd.Currency,
	}}, nil
}
