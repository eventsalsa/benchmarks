package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

type ReverseJournalEntry struct {
	EntryID    uuid.UUID
	Reason     string
	ReversedAt time.Time
}

func DecideReverseJournalEntry(state JournalEntry, cmd ReverseJournalEntry) ([]any, error) {
	if cmd.EntryID == uuid.Nil() || strings.TrimSpace(cmd.Reason) == "" || cmd.ReversedAt.IsZero() {
		return nil, ErrInvalidJournalEntryInput
	}
	if state.Status == StatusNone {
		return nil, ErrJournalEntryNotFound
	}
	reason := strings.TrimSpace(cmd.Reason)
	if state.Status == StatusReversed {
		if state.ReversalReason == reason {
			return nil, nil
		}
		return nil, ErrInvalidJournalEntryState
	}
	if state.Status != StatusPosted {
		return nil, ErrInvalidJournalEntryState
	}

	return []any{
		eventsv1.JournalEntryReversed{
			EntryID:              state.ID,
			TransferID:           state.TransferID,
			SourceAccountID:      state.SourceAccountID,
			DestinationAccountID: state.DestinationAccountID,
			AmountMinor:          state.AmountMinor,
			Currency:             state.Currency,
			Reason:               reason,
			ReversedAt:           cmd.ReversedAt.UTC(),
		},
	}, nil
}
