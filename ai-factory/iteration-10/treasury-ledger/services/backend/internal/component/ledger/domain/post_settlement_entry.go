package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/shared"
)

type PostSettlementEntry struct {
	EntryID              uuid.UUID
	TransferID           uuid.UUID
	SourceAccountID      string
	DestinationAccountID string
	AmountMinor          int64
	Currency             string
	ProviderReference    string
	PostedAt             time.Time
}

func DecidePostSettlementEntry(state JournalEntry, cmd PostSettlementEntry) ([]any, error) {
	if cmd.EntryID == uuid.Nil() || cmd.TransferID == uuid.Nil() {
		return nil, ErrInvalidJournalEntryInput
	}
	if cmd.AmountMinor <= 0 || !shared.IsSupportedCurrency(cmd.Currency) {
		return nil, ErrInvalidJournalEntryInput
	}
	src := strings.TrimSpace(cmd.SourceAccountID)
	dst := strings.TrimSpace(cmd.DestinationAccountID)
	ref := strings.TrimSpace(cmd.ProviderReference)
	if src == "" || dst == "" || src == dst || ref == "" || cmd.PostedAt.IsZero() {
		return nil, ErrInvalidJournalEntryInput
	}
	if state.Status == StatusPosted || state.Status == StatusReversed {
		return nil, nil
	}

	return []any{
		eventsv1.JournalEntryPosted{
			EntryID:              cmd.EntryID,
			TransferID:           cmd.TransferID,
			SourceAccountID:      src,
			DestinationAccountID: dst,
			AmountMinor:          cmd.AmountMinor,
			Currency:             cmd.Currency,
			ProviderReference:    ref,
			PostedAt:             cmd.PostedAt.UTC(),
		},
	}, nil
}
