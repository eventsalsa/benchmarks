package domain

import eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"

// RecordBankSubmissionOutcome records a synchronous bank submission result.
type RecordBankSubmissionOutcome struct {
	PayoutID    string
	Succeeded   bool
	ExternalRef string
	FailureCode string
	Reason      string
	OccurredAt  string
}

// DecideRecordBankSubmissionOutcome validates the command and emits PayoutSubmitted or PayoutFailed.
func DecideRecordBankSubmissionOutcome(state Payout, cmd RecordBankSubmissionOutcome) ([]any, error) {
	if !state.exists() {
		return nil, ErrPayoutNotFound
	}
	if cmd.Succeeded {
		return decideSubmissionSucceeded(state, cmd)
	}
	return decideSubmissionFailed(state, cmd)
}

func decideSubmissionSucceeded(state Payout, cmd RecordBankSubmissionOutcome) ([]any, error) {
	switch state.Status {
	case PayoutStatusPrepared:
		return []any{eventsv1.PayoutSubmitted{
			PayoutID:    state.ID,
			ExternalRef: cmd.ExternalRef,
			SubmittedAt: cmd.OccurredAt,
		}}, nil
	case PayoutStatusSubmitted, PayoutStatusSettled:
		return nil, nil
	case PayoutStatusFailed:
		return nil, ErrInvalidState
	default:
		return nil, ErrInvalidState
	}
}

func decideSubmissionFailed(state Payout, cmd RecordBankSubmissionOutcome) ([]any, error) {
	switch state.Status {
	case PayoutStatusPrepared:
		return []any{eventsv1.PayoutFailed{
			PayoutID:    state.ID,
			FailureCode: cmd.FailureCode,
			Reason:      cmd.Reason,
			FailedAt:    cmd.OccurredAt,
		}}, nil
	case PayoutStatusFailed:
		if state.FailureCode == cmd.FailureCode && state.FailureReason == cmd.Reason {
			return nil, nil
		}
		return nil, ErrInvalidState
	default:
		return nil, ErrInvalidState
	}
}
