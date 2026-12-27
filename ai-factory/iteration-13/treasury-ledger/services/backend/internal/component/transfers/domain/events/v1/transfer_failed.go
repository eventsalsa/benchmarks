package v1

import "time"

// TransferFailed is emitted when the payment provider reports a transfer failure.
type TransferFailed struct {
	TransferID string    `json:"transfer_id"`
	Reason     string    `json:"reason"`
	FailedAt   time.Time `json:"failed_at"`
}
