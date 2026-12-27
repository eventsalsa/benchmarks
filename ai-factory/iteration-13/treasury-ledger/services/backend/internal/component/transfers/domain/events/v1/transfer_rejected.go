package v1

import "time"

// TransferRejected is emitted when a distinct treasury_approver rejects a
// high-value transfer pending dual-control approval.
type TransferRejected struct {
	TransferID string    `json:"transfer_id"`
	RejectedBy string    `json:"rejected_by"`
	Reason     *string   `json:"reason,omitempty"`
	RejectedAt time.Time `json:"rejected_at"`
}
