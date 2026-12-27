package v1

import "time"

// TransferCancelled is emitted when a pending transfer is cancelled by an operator.
type TransferCancelled struct {
	TransferID  string    `json:"transfer_id"`
	Reason      string    `json:"reason"`
	CancelledAt time.Time `json:"cancelled_at"`
}
