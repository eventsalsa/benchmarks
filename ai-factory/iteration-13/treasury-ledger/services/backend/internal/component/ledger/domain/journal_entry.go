package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

const (
	// EntryTypeSettlement identifies a journal entry posted for a settled transfer.
	EntryTypeSettlement = "settlement"
	// EntryTypeReversal identifies a journal entry posted to reverse a settled transfer.
	EntryTypeReversal = "reversal"
)

// JournalEntry is the event-sourced aggregate root for an immutable balanced posting.
// Its stream identity is derived deterministically from TransferID (settlement)
// or ReversalStreamID(TransferID) (reversal) so duplicate deliveries are idempotent no-ops.
type JournalEntry struct {
	ID              string
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	ProviderRef     string
	EntryType       string
	ReversedBy      string
	Reason          string
	PostedAt        time.Time
	Posted          bool
}

// InitialJournalEntry returns the initial empty JournalEntry state.
func InitialJournalEntry(id string) JournalEntry {
	return JournalEntry{ID: id}
}

// EvolveJournalEntry applies a committed JournalEntry event to produce the next state.
func EvolveJournalEntry(state JournalEntry, event any) JournalEntry {
	switch ev := event.(type) {
	case eventsv1.JournalEntryPosted:
		state.ID = ev.JournalEntryID
		state.TransferID = ev.TransferID
		state.DebitAccountID = ev.DebitAccountID
		state.CreditAccountID = ev.CreditAccountID
		state.AmountMinor = ev.AmountMinor
		state.Currency = ev.Currency
		state.ProviderRef = ev.ProviderRef
		state.EntryType = EntryTypeSettlement
		state.PostedAt = ev.PostedAt
		state.Posted = true
	case *eventsv1.JournalEntryPosted:
		if ev != nil {
			return EvolveJournalEntry(state, *ev)
		}
	case eventsv1.ReversalJournalEntryPosted:
		state.ID = ev.JournalEntryID
		state.TransferID = ev.TransferID
		state.DebitAccountID = ev.DebitAccountID
		state.CreditAccountID = ev.CreditAccountID
		state.AmountMinor = ev.AmountMinor
		state.Currency = ev.Currency
		state.ProviderRef = ev.ProviderRef
		state.EntryType = EntryTypeReversal
		state.ReversedBy = ev.ReversedBy
		state.Reason = ev.Reason
		state.PostedAt = ev.PostedAt
		state.Posted = true
	case *eventsv1.ReversalJournalEntryPosted:
		if ev != nil {
			return EvolveJournalEntry(state, *ev)
		}
	}
	return state
}
