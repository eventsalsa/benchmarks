package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

type EraseTransferBankingDetails struct {
	TransferID uuid.UUID
	ErasedAt   time.Time
}

func DecideEraseTransferBankingDetails(state Transfer, cmd EraseTransferBankingDetails) ([]any, error) {
	if cmd.TransferID == uuid.Nil() || cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidTransferInput
	}
	if state.Status == StatusNone {
		return nil, ErrTransferNotFound
	}
	if state.BankingDetailsErased {
		return nil, nil
	}
	if !state.IsTerminal() {
		return nil, ErrInvalidTransferState
	}

	return []any{
		eventsv1.TransferBankingDetailsErased{
			TransferID: state.ID,
			ErasedAt:   cmd.ErasedAt.UTC(),
		},
	}, nil
}
