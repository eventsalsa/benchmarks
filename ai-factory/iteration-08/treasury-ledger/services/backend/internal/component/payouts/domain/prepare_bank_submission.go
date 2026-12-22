package domain

import eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"

// PrepareBankSubmission prepares a queued or retrying payout for bank submission.
type PrepareBankSubmission struct {
	PayoutID   string
	PreparedAt string
}

// DecidePrepareBankSubmission validates the command and emits PayoutSubmissionPrepared.
func DecidePrepareBankSubmission(state Payout, cmd PrepareBankSubmission) ([]any, error) {
	if !state.exists() {
		return nil, ErrPayoutNotFound
	}
	switch state.Status {
	case PayoutStatusPrepared, PayoutStatusSubmitted, PayoutStatusSettled, PayoutStatusFailed:
		return nil, nil
	case PayoutStatusQueued, PayoutStatusRetrying:
		return []any{eventsv1.PayoutSubmissionPrepared{
			PayoutID:       state.ID,
			IdempotencyKey: state.ID,
			AmountCents:    state.AmountCents,
			PreparedAt:     cmd.PreparedAt,
		}}, nil
	default:
		return nil, ErrInvalidState
	}
}
