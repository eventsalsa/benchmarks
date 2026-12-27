package v1

import "time"

// TransferApproved records dual-control approval of a high-value transfer.
type TransferApproved struct {
	TransferID string    `json:"transfer_id"`
	ApprovedBy string    `json:"approved_by"`
	Reason     string    `json:"reason"`
	ApprovedAt time.Time `json:"approved_at"`
}
