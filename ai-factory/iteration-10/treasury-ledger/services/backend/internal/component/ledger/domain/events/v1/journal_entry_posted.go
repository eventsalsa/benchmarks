package v1

import (
	"time"
	"uuid"
)

type JournalEntryPosted struct {
	EntryID              uuid.UUID `json:"entry_id"`
	TransferID           uuid.UUID `json:"transfer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountMinor          int64     `json:"amount_minor"`
	Currency             string    `json:"currency"`
	ProviderReference    string    `json:"provider_reference"`
	PostedAt             time.Time `json:"posted_at"`
}
