package v1

import "time"

// AccountOpened records creation of a new zero-balance ledger account.
type AccountOpened struct {
	AccountID   string    `json:"account_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	AccountType string    `json:"account_type"`
	Currency    string    `json:"currency"`
	OpenedBy    string    `json:"opened_by"`
	OpenedAt    time.Time `json:"opened_at"`
}
