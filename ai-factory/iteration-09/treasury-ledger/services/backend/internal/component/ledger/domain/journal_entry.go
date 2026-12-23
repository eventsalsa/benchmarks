package domain

import (
	"time"

	eventsv1 "example.com/treasury-ledger/internal/component/ledger/domain/events/v1"
)

// JournalEntry is the aggregate state for one settlement posting.
type JournalEntry struct {
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	SettledAt       time.Time
	PostedAt        time.Time
	Posted          bool
	Version         int64
}

// InitialJournalEntry creates an empty journal-entry state for a stream.
func InitialJournalEntry(id string) JournalEntry {
	return JournalEntry{TransferID: id}
}

// EvolveJournalEntry applies a ledger domain event to state.
func EvolveJournalEntry(state JournalEntry, event any) JournalEntry {
	switch e := event.(type) {
	case eventsv1.SettlementPosted:
		state.TransferID = e.TransferID
		state.DebitAccountID = e.DebitAccountID
		state.CreditAccountID = e.CreditAccountID
		state.AmountMinor = e.AmountMinor
		state.Currency = e.Currency
		state.SettledAt = e.SettledAt
		state.PostedAt = e.PostedAt
		state.Posted = true
	}
	state.Version++
	return state
}
