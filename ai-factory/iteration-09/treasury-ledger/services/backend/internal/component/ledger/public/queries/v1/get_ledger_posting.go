package v1

import "time"

// GetLedgerPosting reads one posting by transfer identifier.
type GetLedgerPosting struct {
	TransferID string
}

// LedgerPosting is the posting read model.
type LedgerPosting struct {
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	SettledAt       time.Time
	PostedAt        time.Time
}
