package v1

import "time"

// AccountClosed records closure of a zero-balance open ledger account.
type AccountClosed struct {
	AccountID string    `json:"account_id"`
	ClosedBy  string    `json:"closed_by"`
	Reason    string    `json:"reason"`
	ClosedAt  time.Time `json:"closed_at"`
}
