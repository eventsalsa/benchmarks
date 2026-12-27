package v1

import "time"

// AccountOpened is emitted when a new treasury ledger account is opened.
// AccountNumber and RoutingNumber are encrypted at rest (@encrypt(rotatable)).
type AccountOpened struct {
	AccountID      string    `json:"account_id"`
	OwnerName      string    `json:"owner_name"`
	AccountNumber  string    `json:"account_number"`
	RoutingNumber  string    `json:"routing_number"`
	AccountType    string    `json:"account_type"`
	Currency       string    `json:"currency"`
	AllowOverdraft bool      `json:"allow_overdraft"`
	OpenedAt       time.Time `json:"opened_at"`
}
