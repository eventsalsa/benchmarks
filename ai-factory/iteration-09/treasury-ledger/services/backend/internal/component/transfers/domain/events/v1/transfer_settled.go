package v1

import "time"

// TransferSettled is emitted when the payment provider settles the transfer.
type TransferSettled struct {
	TransferID        string    `json:"transfer_id"`
	CustomerID        string    `json:"customer_id"`
	AmountMinor       int64     `json:"amount_minor"`
	Currency          string    `json:"currency"`
	ProviderReference string    `json:"provider_reference"`
	ProviderEventID   string    `json:"provider_event_id"`
	SettledAt         time.Time `json:"settled_at"`
}
