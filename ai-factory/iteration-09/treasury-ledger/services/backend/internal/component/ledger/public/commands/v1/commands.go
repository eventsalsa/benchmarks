// Package v1 contains version 1 public commands for the ledger context.
package v1

import "time"

// PostSettlement requests a ledger posting for a settled transfer.
type PostSettlement struct {
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	SettledAt       time.Time
	PostedAt        time.Time
}
