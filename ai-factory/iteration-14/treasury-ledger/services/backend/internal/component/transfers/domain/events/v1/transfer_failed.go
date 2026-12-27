package v1

import "time"

// TransferFailed records provider settlement failure for a transfer.
type TransferFailed struct {
	TransferID  string    `json:"transfer_id"`
	ProviderRef string    `json:"provider_ref"`
	ReasonCode  string    `json:"reason_code"`
	FailedAt    time.Time `json:"failed_at"`
}
