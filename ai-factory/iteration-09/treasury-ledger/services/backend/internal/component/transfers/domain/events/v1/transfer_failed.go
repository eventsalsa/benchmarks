package v1

import "time"

// TransferFailed is emitted when the payment provider fails the transfer.
type TransferFailed struct {
	TransferID        string    `json:"transfer_id"`
	CustomerID        string    `json:"customer_id"`
	AmountMinor       int64     `json:"amount_minor"`
	Currency          string    `json:"currency"`
	ProviderReference string    `json:"provider_reference"`
	FailureCode       string    `json:"failure_code"`
	ProviderEventID   string    `json:"provider_event_id"`
	FailedAt          time.Time `json:"failed_at"`
}
