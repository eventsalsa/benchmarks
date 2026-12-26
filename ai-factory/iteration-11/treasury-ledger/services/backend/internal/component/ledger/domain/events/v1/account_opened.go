package v1

import (
	"time"
	"uuid"
)

// AccountOpened records creation of a ledger chart-of-accounts entry.
type AccountOpened struct {
	AccountID   uuid.UUID `json:"account_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	AccountType string    `json:"account_type"`
	Currency    string    `json:"currency"`
	OpenedAt    time.Time `json:"opened_at"`
}
