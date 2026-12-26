package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

type NotifyCustomerOfSettlement struct {
	TransferID   uuid.UUID
	DispatchedAt time.Time
}

func DecideNotifyCustomerOfSettlement(state Transfer, cmd NotifyCustomerOfSettlement) ([]any, error) {
	if cmd.TransferID == uuid.Nil() || cmd.DispatchedAt.IsZero() {
		return nil, ErrInvalidTransferInput
	}
	if state.Status == StatusNone {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusSettled {
		return nil, ErrInvalidTransferState
	}
	if state.SettlementNotified {
		return nil, nil
	}

	return []any{
		eventsv1.TransferNotificationDispatched{
			TransferID:       state.ID,
			CustomerID:       state.CustomerID,
			NotificationKind: "transfer_settled",
			DispatchedAt:     cmd.DispatchedAt.UTC(),
		},
	}, nil
}
