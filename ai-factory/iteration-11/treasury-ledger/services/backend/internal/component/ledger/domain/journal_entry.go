package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// JournalEntry holds the evolved aggregate state for a balanced double-entry posting.
type JournalEntry struct {
	EntryID           uuid.UUID
	TransferID        uuid.UUID
	DebitAccountID    uuid.UUID
	CreditAccountID   uuid.UUID
	AmountCents       int64
	Currency          string
	ProviderReference string
	Posted            bool
	PostedAt          time.Time
}

// PostSettlementEntry requests posting a balanced double-entry for a settled transfer.
type PostSettlementEntry struct {
	EntryID           uuid.UUID
	TransferID        uuid.UUID
	DebitAccountID    uuid.UUID
	CreditAccountID   uuid.UUID
	AmountCents       int64
	Currency          string
	ProviderReference string
	PostedAt          time.Time
}

// InitialJournalEntry returns an empty JournalEntry state for stream id.
func InitialJournalEntry(id string) JournalEntry {
	parsed, _ := uuid.Parse(id)
	return JournalEntry{TransferID: parsed}
}

// EvolveJournalEntry applies a single domain event to JournalEntry.
func EvolveJournalEntry(state JournalEntry, event any) JournalEntry {
	if ev, ok := event.(eventsv1.JournalEntryPosted); ok {
		state.EntryID = ev.EntryID
		state.TransferID = ev.TransferID
		state.DebitAccountID = ev.DebitAccountID
		state.CreditAccountID = ev.CreditAccountID
		state.AmountCents = ev.AmountCents
		state.Currency = ev.Currency
		state.ProviderReference = ev.ProviderReference
		state.Posted = true
		state.PostedAt = ev.PostedAt
	}
	return state
}

// DecidePostSettlementEntry validates and emits JournalEntryPosted (idempotent per transfer_id).
func DecidePostSettlementEntry(state JournalEntry, cmd PostSettlementEntry) ([]any, error) {
	if state.Posted {
		return nil, nil
	}
	if cmd.AmountCents <= 0 {
		return nil, ErrInvalidAmount
	}
	if cmd.DebitAccountID == uuid.Nil() || cmd.CreditAccountID == uuid.Nil() || cmd.DebitAccountID == cmd.CreditAccountID {
		return nil, ErrSameAccount
	}
	if cmd.Currency != "USD" && cmd.Currency != "EUR" {
		return nil, ErrUnsupportedCurrency
	}
	if cmd.EntryID == uuid.Nil() || cmd.TransferID == uuid.Nil() {
		return nil, ErrUnbalancedEntry
	}
	return []any{
		eventsv1.JournalEntryPosted{
			EntryID:           cmd.EntryID,
			TransferID:        cmd.TransferID,
			DebitAccountID:    cmd.DebitAccountID,
			CreditAccountID:   cmd.CreditAccountID,
			AmountCents:       cmd.AmountCents,
			Currency:          cmd.Currency,
			ProviderReference: strings.TrimSpace(cmd.ProviderReference),
			PostedAt:          cmd.PostedAt.UTC(),
		},
	}, nil
}
