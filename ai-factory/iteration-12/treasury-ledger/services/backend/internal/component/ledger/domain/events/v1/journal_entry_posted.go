package v1

import "time"

// JournalEntryPosted records an immutable balanced double-entry posting for a
// settled treasury transfer (-amount_cents on source, +amount_cents on destination).
type JournalEntryPosted struct {
	EntryID              string    `json:"entry_id"`
	TransferID           string    `json:"transfer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountCents          int64     `json:"amount_cents"`
	Currency             string    `json:"currency"`
	PostedAt             time.Time `json:"posted_at"`
}
