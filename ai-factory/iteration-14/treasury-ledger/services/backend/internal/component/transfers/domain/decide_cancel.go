package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// DecideCancelTransfer permits cancellation while the transfer is pending_approval or pending_settlement.
func DecideCancelTransfer(state Transfer, cmd CancelTransfer) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusPendingApproval && state.Status != StatusPendingSettlement {
		return nil, ErrTransferAlreadyFinalized
	}

	cancelledBy := strings.TrimSpace(cmd.CancelledBy)
	reason := strings.TrimSpace(cmd.Reason)
	if cancelledBy == "" || reason == "" || cmd.CancelledAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}

	return []any{
		eventsv1.TransferCancelled{
			TransferID:  state.ID,
			CancelledBy: cancelledBy,
			Reason:      reason,
			CancelledAt: cmd.CancelledAt.UTC(),
		},
	}, nil
}
