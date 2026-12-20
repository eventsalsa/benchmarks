package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/shared"
)

type SubmitExpense struct {
	ExpenseID   string
	EmployeeID  string
	Currency    string
	TotalCents  int64
	Description string
}

func DecideSubmitExpense(state State, cmd SubmitExpense) ([]any, error) {
	if cmd.TotalCents < 1 || cmd.TotalCents > shared.MaxAmountCents {
		return nil, ErrInvalidAmount
	}
	if !shared.IsSupportedCurrency(cmd.Currency) {
		return nil, ErrInvalidCurrency
	}
	description := strings.TrimSpace(cmd.Description)
	if len(description) < 1 || len(description) > 200 {
		return nil, ErrEmptyDescription
	}
	if state.Exists() {
		same := state.EmployeeID == cmd.EmployeeID &&
			state.Currency == cmd.Currency &&
			state.InitialTotalCents == cmd.TotalCents &&
			state.Description == description
		if same {
			return nil, nil
		}
		return nil, ErrExpenseAlreadyExists
	}
	return []any{v1.ExpenseSubmitted{
		ExpenseID:   cmd.ExpenseID,
		EmployeeID:  cmd.EmployeeID,
		Currency:    cmd.Currency,
		TotalCents:  cmd.TotalCents,
		Description: description,
	}}, nil
}
