package v1

import "time"

// TransferCancelled records operator cancellation of a pending transfer.
type TransferCancelled struct {
	TransferID  string    `json:"transfer_id"`
	CancelledBy string    `json:"cancelled_by"`
	Reason      string    `json:"reason"`
	CancelledAt time.Time `json:"cancelled_at"`
}
