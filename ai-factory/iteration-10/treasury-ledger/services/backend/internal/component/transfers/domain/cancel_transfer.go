package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

type CancelTransfer struct {
	TransferID  uuid.UUID
	Reason      string
	CancelledAt time.Time
}

func DecideCancelTransfer(state Transfer, cmd CancelTransfer) ([]any, error) {
	if cmd.TransferID == uuid.Nil() || strings.TrimSpace(cmd.Reason) == "" || cmd.CancelledAt.IsZero() {
		return nil, ErrInvalidTransferInput
	}
	if state.Status == StatusNone {
		return nil, ErrTransferNotFound
	}
	reason := strings.TrimSpace(cmd.Reason)
	if state.Status == StatusCancelled && state.CancelReason == reason {
		return nil, nil
	}
	if state.Status != StatusInitiated {
		return nil, ErrInvalidTransferState
	}

	return []any{
		eventsv1.TransferCancelled{
			TransferID:  state.ID,
			Reason:      reason,
			CancelledAt: cmd.CancelledAt.UTC(),
		},
	}, nil
}
