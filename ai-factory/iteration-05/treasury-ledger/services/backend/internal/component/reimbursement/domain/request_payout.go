package domain

import (
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/shared"
)

type RequestPayout struct {
	ReimbursementID string
	ExpenseID       string
	EmployeeID      string
	Currency        string
	AmountCents     int64
	RequestedAt     time.Time
}

func DecideRequestPayout(state State, cmd RequestPayout) ([]any, error) {
	if cmd.AmountCents < 1 || cmd.AmountCents > shared.MaxAmountCents {
		return nil, ErrInvalidAmount
	}
	if !shared.IsSupportedCurrency(cmd.Currency) {
		return nil, ErrInvalidCurrency
	}
	if state.Exists() {
		return nil, nil
	}
	return []any{v1.PayoutRequested{
		ReimbursementID: cmd.ReimbursementID,
		ExpenseID:       cmd.ExpenseID,
		EmployeeID:      cmd.EmployeeID,
		Currency:        cmd.Currency,
		AmountCents:     cmd.AmountCents,
		RequestedAt:     cmd.RequestedAt,
	}}, nil
}
