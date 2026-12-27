package v1

import "time"

// ReversalJournalEntryPosted is emitted when a balanced reversing double-entry
// posting is recorded for a reversed transfer.
type ReversalJournalEntryPosted struct {
	JournalEntryID  string    `json:"journal_entry_id"`
	TransferID      string    `json:"transfer_id"`
	DebitAccountID  string    `json:"debit_account_id"`
	CreditAccountID string    `json:"credit_account_id"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	ProviderRef     string    `json:"provider_ref"`
	ReversedBy      string    `json:"reversed_by"`
	Reason          string    `json:"reason"`
	PostedAt        time.Time `json:"posted_at"`
}
