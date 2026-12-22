package domain

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
)

// RecordBankWebhook records a verified inbound bank callback.
type RecordBankWebhook struct {
	PayoutID    string
	ExternalRef string
	Status      string
	FailureCode string
	Reason      string
	OccurredAt  string
}

// DecideRecordBankWebhook validates the command and emits PayoutSettled or PayoutFailed.
func DecideRecordBankWebhook(state Payout, cmd RecordBankWebhook) ([]any, error) {
	if !state.exists() {
		return nil, ErrPayoutNotFound
	}
	switch strings.TrimSpace(cmd.Status) {
	case "settled":
		return decideWebhookSettled(state, cmd)
	case "failed":
		return decideWebhookFailed(state, cmd)
	default:
		return nil, ErrInvalidWebhook
	}
}

func decideWebhookSettled(state Payout, cmd RecordBankWebhook) ([]any, error) {
	if state.Status == PayoutStatusSettled {
		return nil, nil
	}
	return []any{eventsv1.PayoutSettled{
		PayoutID:    state.ID,
		ExternalRef: cmd.ExternalRef,
		SettledAt:   cmd.OccurredAt,
	}}, nil
}

func decideWebhookFailed(state Payout, cmd RecordBankWebhook) ([]any, error) {
	if state.Status == PayoutStatusSettled {
		return nil, ErrInvalidState
	}
	if state.Status == PayoutStatusFailed {
		return nil, nil
	}
	return []any{eventsv1.PayoutFailed{
		PayoutID:    state.ID,
		FailureCode: cmd.FailureCode,
		Reason:      cmd.Reason,
		FailedAt:    cmd.OccurredAt,
	}}, nil
}
