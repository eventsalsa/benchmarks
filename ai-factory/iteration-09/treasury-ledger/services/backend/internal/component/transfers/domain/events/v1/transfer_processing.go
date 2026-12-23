package v1

import "time"

// TransferProcessing is emitted when the payment provider reports processing.
type TransferProcessing struct {
	TransferID        string    `json:"transfer_id"`
	CustomerID        string    `json:"customer_id"`
	AmountMinor       int64     `json:"amount_minor"`
	Currency          string    `json:"currency"`
	ProviderReference string    `json:"provider_reference"`
	ProviderEventID   string    `json:"provider_event_id"`
	OccurredAt        time.Time `json:"occurred_at"`
}
