package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// DecideRecordSettlement transitions a pending transfer to settled, or returns
// an idempotent no-op for duplicate callbacks matching ProviderEventID.
func DecideRecordSettlement(state Transfer, cmd RecordSettlement) ([]any, error) {
	if strings.TrimSpace(cmd.ProviderEventID) == "" {
		return nil, ErrInvalidProviderCall
	}
	switch state.Status {
	case StatusNone:
		return nil, ErrTransferNotFound
	case StatusFailed:
		return nil, ErrAlreadyFailed
	case StatusSettled:
		if state.ProviderEventID == cmd.ProviderEventID {
			return nil, nil
		}
		return nil, ErrSettlementConflict
	case StatusPending:
		return []any{
			eventsv1.TransferSettled{
				TransferID:           state.ID,
				SourceAccountID:      state.SourceAccountID,
				DestinationAccountID: state.DestinationAccountID,
				AmountCents:          state.AmountCents,
				Currency:             state.Currency,
				ProviderEventID:      cmd.ProviderEventID,
				SettledAt:            cmd.SettledAt.UTC(),
			},
		}, nil
	default:
		return nil, ErrTransferNotFound
	}
}
