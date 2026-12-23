package v1

import "time"

// SettlementPosted records a balanced double-entry posting for a settled transfer.
type SettlementPosted struct {
	TransferID      string    `json:"transfer_id"`
	DebitAccountID  string    `json:"debit_account_id"`
	CreditAccountID string    `json:"credit_account_id"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	SettledAt       time.Time `json:"settled_at"`
	PostedAt        time.Time `json:"posted_at"`
}
