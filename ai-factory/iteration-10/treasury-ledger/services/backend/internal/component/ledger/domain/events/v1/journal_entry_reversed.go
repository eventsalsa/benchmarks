package v1

import (
	"time"
	"uuid"
)

type JournalEntryReversed struct {
	EntryID              uuid.UUID `json:"entry_id"`
	TransferID           uuid.UUID `json:"transfer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountMinor          int64     `json:"amount_minor"`
	Currency             string    `json:"currency"`
	Reason               string    `json:"reason"`
	ReversedAt           time.Time `json:"reversed_at"`
}
