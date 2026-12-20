package domain

import (
	"strings"
	"time"

	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v2"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/shared"
)

type RequestPayout struct {
	ReimbursementID string
	ExpenseID       string
	EmployeeID      string
	Currency        string
	AmountCents     int64
	CostCenter      string
	RequestedAt     time.Time
}

func DecideRequestPayout(state State, cmd RequestPayout) ([]any, error) {
	if cmd.AmountCents < 1 || cmd.AmountCents > shared.MaxAmountCents {
		return nil, ErrInvalidAmount
	}
	if !shared.IsSupportedCurrency(cmd.Currency) {
		return nil, ErrInvalidCurrency
	}
	costCenter := strings.TrimSpace(cmd.CostCenter)
	if len(costCenter) < 1 || len(costCenter) > 64 {
		return nil, ErrInvalidCostCenter
	}
	if state.Exists() {
		return nil, nil
	}
	return []any{v2.PayoutRequested{
		ReimbursementID: cmd.ReimbursementID,
		ExpenseID:       cmd.ExpenseID,
		EmployeeID:      cmd.EmployeeID,
		Currency:        cmd.Currency,
		AmountCents:     cmd.AmountCents,
		CostCenter:      costCenter,
		RequestedAt:     cmd.RequestedAt,
	}}, nil
}
