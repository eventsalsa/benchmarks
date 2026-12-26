package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// JournalEntry is the aggregate state for an immutable double-entry posting.
type JournalEntry struct {
	EntryID              string
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountCents          int64
	Currency             string
	Posted               bool
	PostedAt             time.Time
}

// InitialJournalEntry returns the empty initial state for a JournalEntry stream.
func InitialJournalEntry(id string) JournalEntry {
	return JournalEntry{EntryID: id}
}

// EvolveJournalEntry folds a domain event into the JournalEntry aggregate state.
func EvolveJournalEntry(state JournalEntry, event any) JournalEntry {
	switch ev := event.(type) {
	case eventsv1.JournalEntryPosted:
		state.EntryID = ev.EntryID
		state.TransferID = ev.TransferID
		state.SourceAccountID = ev.SourceAccountID
		state.DestinationAccountID = ev.DestinationAccountID
		state.AmountCents = ev.AmountCents
		state.Currency = ev.Currency
		state.Posted = true
		state.PostedAt = ev.PostedAt.UTC()
	}
	return state
}
