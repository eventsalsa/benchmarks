package v1

import "time"

// TransferApproved is emitted when a distinct treasury_approver approves a
// high-value transfer pending dual-control approval.
type TransferApproved struct {
	TransferID string    `json:"transfer_id"`
	ApprovedBy string    `json:"approved_by"`
	Reason     *string   `json:"reason,omitempty"`
	ApprovedAt time.Time `json:"approved_at"`
}
