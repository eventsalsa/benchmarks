package domain

import (
	"strings"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
)

type MarkPayoutFailed struct {
	ReimbursementID string
	FailureReason   string
	FailedAt        time.Time
}

func DecideMarkPayoutFailed(state State, cmd MarkPayoutFailed) ([]any, error) {
	if !state.Exists() {
		return nil, ErrPayoutNotFound
	}
	failureReason := strings.TrimSpace(cmd.FailureReason)
	if len(failureReason) < 1 || len(failureReason) > 200 {
		return nil, ErrEmptyFailureReason
	}
	if state.Status == StatusFailed {
		return nil, nil
	}
	if state.Status == StatusSucceeded {
		return nil, ErrPayoutAlreadySucceeded
	}
	return []any{v1.PayoutFailed{
		ReimbursementID: state.ID,
		ExpenseID:       state.ExpenseID,
		FailureReason:   failureReason,
		FailedAt:        cmd.FailedAt,
	}}, nil
}
