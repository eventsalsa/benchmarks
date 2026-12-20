package domain

import (
	"strings"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
)

type MarkPayoutSucceeded struct {
	ReimbursementID string
	BankReference   string
	SettledAt       time.Time
}

func DecideMarkPayoutSucceeded(state State, cmd MarkPayoutSucceeded) ([]any, error) {
	if !state.Exists() {
		return nil, ErrPayoutNotFound
	}
	bankReference := strings.TrimSpace(cmd.BankReference)
	if len(bankReference) < 1 || len(bankReference) > 120 {
		return nil, ErrEmptyBankReference
	}
	if state.Status == StatusSucceeded {
		return nil, nil
	}
	if state.Status == StatusFailed {
		return nil, ErrPayoutAlreadyFailed
	}
	return []any{v1.PayoutSucceeded{
		ReimbursementID: state.ID,
		ExpenseID:       state.ExpenseID,
		BankReference:   bankReference,
		SettledAt:       cmd.SettledAt,
	}}, nil
}
