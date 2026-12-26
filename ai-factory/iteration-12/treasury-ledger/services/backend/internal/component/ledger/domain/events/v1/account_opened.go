package v1

import "time"

// AccountOpened records opening of a treasury account.
// AccountNumber and RoutingNumber are protected by rotatable envelope encryption
// at the persistence layer.
type AccountOpened struct {
	AccountID     string    `json:"account_id"`
	OwnerName     string    `json:"owner_name"`
	Currency      string    `json:"currency"`
	AccountNumber string    `json:"account_number"`
	RoutingNumber string    `json:"routing_number"`
	OpenedAt      time.Time `json:"opened_at"`
}
