package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public"
)

func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidJournalEntryInput):
		return command.Reject(public.ErrInvalidJournalEntryInput)
	case errors.Is(err, domain.ErrJournalEntryNotFound):
		return command.Reject(public.ErrJournalEntryNotFound)
	case errors.Is(err, domain.ErrInvalidJournalEntryState):
		return command.Reject(public.ErrInvalidJournalEntryState)
	default:
		return err
	}
}
