package v1

import (
	"time"
	"uuid"
)

// JournalEntryPosted records an atomic, balanced double-entry posting for a settled transfer.
type JournalEntryPosted struct {
	EntryID           uuid.UUID `json:"entry_id"`
	TransferID        uuid.UUID `json:"transfer_id"`
	DebitAccountID    uuid.UUID `json:"debit_account_id"`
	CreditAccountID   uuid.UUID `json:"credit_account_id"`
	AmountCents       int64     `json:"amount_cents"`
	Currency          string    `json:"currency"`
	ProviderReference string    `json:"provider_reference"`
	PostedAt          time.Time `json:"posted_at"`
}
