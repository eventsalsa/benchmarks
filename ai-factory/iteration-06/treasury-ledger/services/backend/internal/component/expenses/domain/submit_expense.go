package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

type SubmitExpense struct {
	ExpenseID   string
	EmployeeID  string
	AmountCents int64
	Currency    string
	Description string
	SubmittedAt string
}

func DecideSubmitExpense(state Expense, cmd SubmitExpense) ([]Event, error) {
	if strings.TrimSpace(cmd.ExpenseID) == "" {
		return nil, ErrInvalidExpenseID
	}
	if strings.TrimSpace(cmd.EmployeeID) == "" {
		return nil, ErrInvalidEmployeeID
	}
	if cmd.AmountCents <= 0 {
		return nil, ErrAmountMustBePositive
	}
	if !IsSupportedCurrency(cmd.Currency) {
		return nil, ErrUnsupportedCurrency
	}
	if strings.TrimSpace(cmd.Description) == "" {
		return nil, ErrDescriptionRequired
	}
	if state.Status != "" {
		if state.EmployeeID == cmd.EmployeeID &&
			state.AmountCents == cmd.AmountCents &&
			state.Currency == cmd.Currency &&
			state.Description == cmd.Description {
			return nil, nil
		}
		return nil, ErrExpenseAlreadySubmitted
	}
	return []Event{eventsv1.ExpenseSubmitted{
		ExpenseID:   cmd.ExpenseID,
		EmployeeID:  cmd.EmployeeID,
		AmountCents: cmd.AmountCents,
		Currency:    cmd.Currency,
		Description: cmd.Description,
		SubmittedAt: cmd.SubmittedAt,
	}}, nil
}
