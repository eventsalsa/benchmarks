package domain

import (
	"strings"

	eventsv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
)

// DecideRecordPaymentProviderWebhook applies a provider callback to the transfer.
func DecideRecordPaymentProviderWebhook(state Transfer, cmd RecordPaymentProviderWebhook) ([]any, error) {
	if state.Status == "" || state.Version == 0 {
		return nil, ErrTransferNotFound
	}
	if strings.TrimSpace(cmd.ProviderReference) == "" {
		return nil, ErrProviderReferenceMissing
	}
	if cmd.Status == ProviderStatusFailed && strings.TrimSpace(cmd.FailureCode) == "" {
		return nil, ErrFailureCodeMissing
	}
	switch cmd.Status {
	case ProviderStatusProcessing, ProviderStatusSettled, ProviderStatusFailed:
	default:
		return nil, ErrInvalidProviderStatus
	}
	if state.Status == StatusSettled || state.Status == StatusFailed {
		return nil, nil
	}
	switch cmd.Status {
	case ProviderStatusProcessing:
		if state.Status == StatusProcessing {
			return nil, nil
		}
		return []any{eventsv1.TransferProcessing{
			TransferID:        state.ID,
			CustomerID:        state.CustomerID,
			AmountMinor:       state.AmountMinor,
			Currency:          state.Currency,
			ProviderReference: strings.TrimSpace(cmd.ProviderReference),
			ProviderEventID:   cmd.ProviderEventID,
			OccurredAt:        cmd.OccurredAt,
		}}, nil
	case ProviderStatusSettled:
		return []any{eventsv1.TransferSettled{
			TransferID:        state.ID,
			CustomerID:        state.CustomerID,
			AmountMinor:       state.AmountMinor,
			Currency:          state.Currency,
			ProviderReference: strings.TrimSpace(cmd.ProviderReference),
			ProviderEventID:   cmd.ProviderEventID,
			SettledAt:         cmd.OccurredAt,
		}}, nil
	case ProviderStatusFailed:
		return []any{eventsv1.TransferFailed{
			TransferID:        state.ID,
			CustomerID:        state.CustomerID,
			AmountMinor:       state.AmountMinor,
			Currency:          state.Currency,
			ProviderReference: strings.TrimSpace(cmd.ProviderReference),
			FailureCode:       strings.TrimSpace(cmd.FailureCode),
			ProviderEventID:   cmd.ProviderEventID,
			FailedAt:          cmd.OccurredAt,
		}}, nil
	default:
		return nil, ErrInvalidProviderStatus
	}
}
