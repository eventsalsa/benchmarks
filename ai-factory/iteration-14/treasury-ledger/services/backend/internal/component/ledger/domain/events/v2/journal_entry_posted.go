package v2

import (
	"slices"
	"strings"
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// JournalLine aliases the immutable v1 JournalLine leg representation.
type JournalLine = eventsv1.JournalLine

// JournalEntryPosted records an immutable balanced double-entry journal posting (v2).
// Adds EntryType (manual|settlement|reversal) and optional ReversesEntryID.
type JournalEntryPosted struct {
	EntryID          string        `json:"entry_id"`
	SourceTransferID *string       `json:"source_transfer_id,omitempty"`
	EntryType        string        `json:"entry_type"`
	ReversesEntryID  *string       `json:"reverses_entry_id,omitempty"`
	IdempotencyKey   string        `json:"idempotency_key"`
	Currency         string        `json:"currency"`
	TotalMinor       int64         `json:"total_minor"`
	Description      string        `json:"description"`
	PostedBy         string        `json:"posted_by"`
	PostedAt         time.Time     `json:"posted_at"`
	Lines            []JournalLine `json:"lines"`
}

// UpcastJournalEntryPostedV1ToV2 upcasts a historical Release 1 JournalEntryPosted v1
// event to v2, setting EntryType to "settlement" when SourceTransferID is present and "manual"
// otherwise, with ReversesEntryID set to nil.
func UpcastJournalEntryPostedV1ToV2(old eventsv1.JournalEntryPosted) JournalEntryPosted {
	entryType := "manual"
	if old.SourceTransferID != nil && strings.TrimSpace(*old.SourceTransferID) != "" {
		entryType = "settlement"
	}
	return JournalEntryPosted{
		EntryID:          old.EntryID,
		SourceTransferID: old.SourceTransferID,
		EntryType:        entryType,
		ReversesEntryID:  nil,
		IdempotencyKey:   old.IdempotencyKey,
		Currency:         old.Currency,
		TotalMinor:       old.TotalMinor,
		Description:      old.Description,
		PostedBy:         old.PostedBy,
		PostedAt:         old.PostedAt,
		Lines:            slices.Clone(old.Lines),
	}
}
