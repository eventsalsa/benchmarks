package v1

import "time"

// TransferRejected records terminal dual-control rejection of a high-value transfer.
type TransferRejected struct {
	TransferID string    `json:"transfer_id"`
	RejectedBy string    `json:"rejected_by"`
	Reason     string    `json:"reason"`
	RejectedAt time.Time `json:"rejected_at"`
}
