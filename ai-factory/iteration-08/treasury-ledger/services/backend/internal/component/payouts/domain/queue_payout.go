package domain

import (
	"strings"

	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
)

// PayoutIDFor returns the deterministic payout identifier for an expense.
func PayoutIDFor(expenseID string) string {
	return "payout-" + expenseID
}

// QueuePayout queues a payout for an approved expense.
type QueuePayout struct {
	PayoutID    string
	ExpenseID   string
	RecipientID string
	AmountCents int64
	Currency    string
	CostCenter  string
	QueuedAt    string
}

// DecideQueuePayout validates the command and emits PayoutQueued.
func DecideQueuePayout(state Payout, cmd QueuePayout) ([]any, error) {
	if strings.TrimSpace(cmd.PayoutID) == "" ||
		strings.TrimSpace(cmd.ExpenseID) == "" ||
		strings.TrimSpace(cmd.RecipientID) == "" ||
		cmd.AmountCents <= 0 ||
		cmd.PayoutID != PayoutIDFor(cmd.ExpenseID) {
		return nil, ErrInvalidPayout
	}
	if state.exists() {
		if state.ExpenseID == cmd.ExpenseID &&
			state.RecipientID == cmd.RecipientID &&
			state.AmountCents == cmd.AmountCents {
			return nil, nil
		}
		return nil, ErrPayoutConflict
	}

	event := eventsv2.PayoutQueued{
		PayoutID:    cmd.PayoutID,
		ExpenseID:   cmd.ExpenseID,
		RecipientID: cmd.RecipientID,
		AmountCents: cmd.AmountCents,
		Currency:    cmd.Currency,
		CostCenter:  cmd.CostCenter,
		QueuedAt:    cmd.QueuedAt,
	}
	return []any{event.WithDefaults()}, nil
}
