package v1

import "time"

// JournalLine represents one immutable leg of a posted JournalEntry.
type JournalLine struct {
	AccountID   string `json:"account_id"`
	Direction   string `json:"direction"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// JournalEntryPosted records an immutable balanced double-entry journal posting.
type JournalEntryPosted struct {
	EntryID          string        `json:"entry_id"`
	SourceTransferID *string       `json:"source_transfer_id,omitempty"`
	IdempotencyKey   string        `json:"idempotency_key"`
	Currency         string        `json:"currency"`
	TotalMinor       int64         `json:"total_minor"`
	Description      string        `json:"description"`
	PostedBy         string        `json:"posted_by"`
	PostedAt         time.Time     `json:"posted_at"`
	Lines            []JournalLine `json:"lines"`
}
