package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// DecideEraseBankDetails emits TransferBankDetailsErased idempotently for an existing transfer.
func DecideEraseBankDetails(state Transfer, cmd EraseBankDetails) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}
	if state.BankDetailsErased {
		return nil, nil
	}

	erasedBy := strings.TrimSpace(cmd.ErasedBy)
	if erasedBy == "" || cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}

	return []any{
		eventsv1.TransferBankDetailsErased{
			TransferID: state.ID,
			ErasedBy:   erasedBy,
			ErasedAt:   cmd.ErasedAt.UTC(),
		},
	}, nil
}
