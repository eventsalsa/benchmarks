package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// DecideRecordFailure transitions a pending transfer to failed, or returns
// an idempotent no-op for duplicate callbacks matching ProviderEventID.
func DecideRecordFailure(state Transfer, cmd RecordTransferFailure) ([]any, error) {
	if strings.TrimSpace(cmd.ProviderEventID) == "" || strings.TrimSpace(cmd.Reason) == "" {
		return nil, ErrInvalidProviderCall
	}
	switch state.Status {
	case StatusNone:
		return nil, ErrTransferNotFound
	case StatusSettled:
		return nil, ErrAlreadySettled
	case StatusFailed:
		if state.ProviderEventID == cmd.ProviderEventID {
			return nil, nil
		}
		return nil, ErrSettlementConflict
	case StatusPending:
		return []any{
			eventsv1.TransferFailed{
				TransferID:      state.ID,
				ProviderEventID: cmd.ProviderEventID,
				Reason:          strings.TrimSpace(cmd.Reason),
				FailedAt:        cmd.FailedAt.UTC(),
			},
		}, nil
	default:
		return nil, ErrTransferNotFound
	}
}
