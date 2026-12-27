package v1

import "time"

// TransferReversed records initiation of reversal for a completed settled transfer.
type TransferReversed struct {
	TransferID             string    `json:"transfer_id"`
	OriginalJournalEntryID string    `json:"original_journal_entry_id"`
	SourceAccountID        string    `json:"source_account_id"`
	DestinationAccountID   string    `json:"destination_account_id"`
	AmountMinor            int64     `json:"amount_minor"`
	Currency               string    `json:"currency"`
	ReversedBy             string    `json:"reversed_by"`
	Reason                 string    `json:"reason"`
	ReversedAt             time.Time `json:"reversed_at"`
}
