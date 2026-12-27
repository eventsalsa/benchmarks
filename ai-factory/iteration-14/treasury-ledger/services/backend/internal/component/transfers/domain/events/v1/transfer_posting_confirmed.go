package v1

import "time"

// TransferPostingConfirmed records confirmation that the balanced ledger entry committed.
type TransferPostingConfirmed struct {
	TransferID     string    `json:"transfer_id"`
	JournalEntryID string    `json:"journal_entry_id"`
	AmountMinor    int64     `json:"amount_minor"`
	Currency       string    `json:"currency"`
	ConfirmedAt    time.Time `json:"confirmed_at"`
}
