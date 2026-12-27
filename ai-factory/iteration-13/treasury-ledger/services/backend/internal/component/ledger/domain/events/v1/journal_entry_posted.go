package v1

import "time"

// JournalEntryPosted is emitted when a balanced double-entry posting is recorded.
type JournalEntryPosted struct {
	JournalEntryID  string    `json:"journal_entry_id"`
	TransferID      string    `json:"transfer_id"`
	DebitAccountID  string    `json:"debit_account_id"`
	CreditAccountID string    `json:"credit_account_id"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	ProviderRef     string    `json:"provider_ref"`
	PostedAt        time.Time `json:"posted_at"`
}
