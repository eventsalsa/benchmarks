package v1

import "time"

// TransferSubmitted is emitted when a transfer is submitted to the payment provider.
type TransferSubmitted struct {
	TransferID  string    `json:"transfer_id"`
	ProviderRef string    `json:"provider_ref"`
	SubmittedAt time.Time `json:"submitted_at"`
}
