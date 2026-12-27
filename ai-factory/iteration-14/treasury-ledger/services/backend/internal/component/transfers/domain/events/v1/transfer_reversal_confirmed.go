package v1

import "time"

// TransferReversalConfirmed records confirmation that the reversing ledger entry committed.
type TransferReversalConfirmed struct {
	TransferID             string    `json:"transfer_id"`
	ReversalJournalEntryID string    `json:"reversal_journal_entry_id"`
	AmountMinor            int64     `json:"amount_minor"`
	Currency               string    `json:"currency"`
	ConfirmedAt            time.Time `json:"confirmed_at"`
}
