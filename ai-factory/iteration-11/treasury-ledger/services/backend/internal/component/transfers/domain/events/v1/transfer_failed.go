package v1

import (
	"time"
	"uuid"
)

// TransferFailed records confirmation from the payment provider that a transfer failed.
type TransferFailed struct {
	TransferID        uuid.UUID `json:"transfer_id"`
	ProviderReference string    `json:"provider_reference"`
	Reason            string    `json:"reason"`
	FailedAt          time.Time `json:"failed_at"`
}
