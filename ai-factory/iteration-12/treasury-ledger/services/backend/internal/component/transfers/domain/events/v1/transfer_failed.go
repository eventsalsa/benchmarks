package v1

import "time"

// TransferFailed records a terminal failure reported by the payment provider.
type TransferFailed struct {
	TransferID      string    `json:"transfer_id"`
	ProviderEventID string    `json:"provider_event_id"`
	Reason          string    `json:"reason"`
	FailedAt        time.Time `json:"failed_at"`
}
