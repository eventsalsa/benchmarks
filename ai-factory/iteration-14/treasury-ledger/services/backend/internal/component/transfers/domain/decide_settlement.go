package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// DecideRecordSettlementCallback enforces settlement transitions, mismatches, idempotent noop, and conflicts.
func DecideRecordSettlementCallback(state Transfer, cmd RecordSettlementCallback) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}

	outcome := strings.TrimSpace(cmd.Outcome)
	currency := strings.TrimSpace(cmd.Currency)
	providerRef := strings.TrimSpace(cmd.ProviderRef)
	reasonCode := strings.TrimSpace(cmd.ReasonCode)

	if (outcome != SettlementOutcomeSettled && outcome != SettlementOutcomeFailed) ||
		providerRef == "" ||
		cmd.OccurredAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}

	switch state.Status {
	case StatusSettled, StatusCompleted:
		if outcome == SettlementOutcomeSettled &&
			providerRef == state.ProviderRef &&
			cmd.AmountMinor == state.AmountMinor &&
			currency == state.Currency {
			return nil, nil
		}
		return nil, ErrSettlementStateConflict
	case StatusFailed:
		if outcome == SettlementOutcomeFailed &&
			providerRef == state.ProviderRef &&
			reasonCode == state.FailureReasonCode &&
			cmd.AmountMinor == state.AmountMinor &&
			currency == state.Currency {
			return nil, nil
		}
		return nil, ErrSettlementStateConflict
	case StatusCancelled, StatusPendingApproval, StatusRejected, StatusReversalPending, StatusReversed:
		return nil, ErrSettlementStateConflict
	case StatusPendingSettlement:
		if cmd.AmountMinor != state.AmountMinor || currency != state.Currency {
			return nil, ErrSettlementMismatch
		}
		if outcome == SettlementOutcomeSettled {
			return []any{
				eventsv1.TransferSettled{
					TransferID:           state.ID,
					SourceAccountID:      state.SourceAccountID,
					DestinationAccountID: state.DestinationAccountID,
					AmountMinor:          state.AmountMinor,
					Currency:             state.Currency,
					ProviderRef:          providerRef,
					SettledAt:            cmd.OccurredAt.UTC(),
				},
			}, nil
		}
		return []any{
			eventsv1.TransferFailed{
				TransferID:  state.ID,
				ProviderRef: providerRef,
				ReasonCode:  reasonCode,
				FailedAt:    cmd.OccurredAt.UTC(),
			},
		}, nil
	default:
		return nil, ErrSettlementStateConflict
	}
}
