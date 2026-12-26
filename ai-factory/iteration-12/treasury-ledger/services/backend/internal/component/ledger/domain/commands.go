package domain

import "time"

// OpenAccount requests creation of a new treasury ledger account.
type OpenAccount struct {
	AccountID     string
	OwnerName     string
	Currency      string
	AccountNumber string
	RoutingNumber string
	OpenedAt      time.Time
}

// PostTransferEntry is an internal policy-only command triggered when a
// transfer settlement integration contract is received.
type PostTransferEntry struct {
	EntryID              string
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountCents          int64
	Currency             string
	PostedAt             time.Time
}
