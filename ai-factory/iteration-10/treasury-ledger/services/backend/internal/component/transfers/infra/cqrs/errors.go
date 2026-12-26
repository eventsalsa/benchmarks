package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
)

// ClassifyError maps domain and encryption refusals to exported public sentinels wrapped with command.Reject.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidTransferInput):
		return command.Reject(public.ErrInvalidTransferInput)
	case errors.Is(err, domain.ErrTransferNotFound):
		return command.Reject(public.ErrTransferNotFound)
	case errors.Is(err, domain.ErrDuplicateIdempotencyKey):
		return command.Reject(public.ErrDuplicateIdempotencyKey)
	case errors.Is(err, encryption.ErrKeyExists):
		return command.Reject(public.ErrDuplicateIdempotencyKey)
	case errors.Is(err, domain.ErrInvalidTransferState):
		return command.Reject(public.ErrInvalidTransferState)
	case errors.Is(err, encryption.ErrKeyDestroyed):
		return command.Reject(public.ErrBankingDetailsDestroyed)
	default:
		return err
	}
}
