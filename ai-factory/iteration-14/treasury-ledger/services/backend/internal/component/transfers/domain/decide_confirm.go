package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecideConfirmLedgerPosting transitions a settled transfer to completed after matching ledger posting.
func DecideConfirmLedgerPosting(state Transfer, cmd ConfirmLedgerPosting) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}

	entryID := strings.TrimSpace(cmd.JournalEntryID)
	currency := strings.TrimSpace(cmd.Currency)
	if !shared.IsValidUUID(entryID) || cmd.AmountMinor <= 0 || !shared.IsValidCurrency(currency) || cmd.ConfirmedAt.IsZero() {
		return nil, ErrPostingMismatch
	}

	if state.Status == StatusCompleted {
		if state.JournalEntryID == entryID &&
			state.AmountMinor == cmd.AmountMinor &&
			state.Currency == currency {
			return nil, nil
		}
		return nil, ErrPostingMismatch
	}
	if state.Status != StatusSettled {
		return nil, ErrTransferNotSettled
	}
	if state.AmountMinor != cmd.AmountMinor || state.Currency != currency {
		return nil, ErrPostingMismatch
	}

	return []any{
		eventsv1.TransferPostingConfirmed{
			TransferID:     state.ID,
			JournalEntryID: entryID,
			AmountMinor:    state.AmountMinor,
			Currency:       state.Currency,
			ConfirmedAt:    cmd.ConfirmedAt.UTC(),
		},
	}, nil
}
