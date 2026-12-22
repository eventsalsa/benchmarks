package queries

// GetPayoutLedgerEntry requests a single payout ledger entry by identifier.
type GetPayoutLedgerEntry struct {
	PayoutID string `json:"payout_id"`
}
