package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/shared"
)

type AddReceiptLine struct {
	ExpenseID   string
	EmployeeID  string
	LineID      string
	Merchant    string
	AmountCents int64
}

func DecideAddReceiptLine(state State, cmd AddReceiptLine) ([]any, error) {
	if !state.Exists() {
		return nil, ErrExpenseNotFound
	}
	if state.Status != StatusPending {
		return nil, ErrExpenseNotPending
	}
	if state.EmployeeID != cmd.EmployeeID {
		return nil, ErrWrongEmployee
	}
	if cmd.AmountCents < 1 || cmd.AmountCents > shared.MaxAmountCents {
		return nil, ErrInvalidAmount
	}
	merchant := strings.TrimSpace(cmd.Merchant)
	if len(merchant) < 1 || len(merchant) > 120 {
		return nil, ErrEmptyMerchant
	}
	if existing, ok := state.Lines[cmd.LineID]; ok {
		if existing.Merchant == merchant && existing.AmountCents == cmd.AmountCents {
			return nil, nil
		}
		return nil, ErrDuplicateLineConflict
	}
	if state.TotalCents+cmd.AmountCents > shared.MaxAmountCents {
		return nil, ErrTotalExceedsLimit
	}
	return []any{v1.ReceiptLineAdded{
		ExpenseID:   cmd.ExpenseID,
		LineID:      cmd.LineID,
		Merchant:    merchant,
		AmountCents: cmd.AmountCents,
	}}, nil
}
