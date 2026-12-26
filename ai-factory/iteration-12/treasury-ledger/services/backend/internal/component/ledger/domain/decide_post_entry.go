package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecidePostTransferEntry validates a balanced double-entry posting and emits
// JournalEntryPosted, or returns an idempotent no-op if already posted.
func DecidePostTransferEntry(state JournalEntry, cmd PostTransferEntry) ([]any, error) {
	if state.Posted {
		return nil, nil
	}
	if strings.TrimSpace(cmd.EntryID) == "" ||
		strings.TrimSpace(cmd.TransferID) == "" ||
		strings.TrimSpace(cmd.SourceAccountID) == "" ||
		strings.TrimSpace(cmd.DestinationAccountID) == "" ||
		cmd.SourceAccountID == cmd.DestinationAccountID ||
		cmd.AmountCents <= 0 ||
		!shared.IsValidCurrency(cmd.Currency) {
		return nil, ErrInvalidEntry
	}
	return []any{
		eventsv1.JournalEntryPosted{
			EntryID:              cmd.EntryID,
			TransferID:           cmd.TransferID,
			SourceAccountID:      cmd.SourceAccountID,
			DestinationAccountID: cmd.DestinationAccountID,
			AmountCents:          cmd.AmountCents,
			Currency:             cmd.Currency,
			PostedAt:             cmd.PostedAt.UTC(),
		},
	}, nil
}
