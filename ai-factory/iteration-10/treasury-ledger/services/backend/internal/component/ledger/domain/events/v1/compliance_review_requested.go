package v1

import (
	"time"
	"uuid"
)

type ComplianceReviewRequested struct {
	EntryID           uuid.UUID `json:"entry_id"`
	TransferID        uuid.UUID `json:"transfer_id"`
	AmountMinor       int64     `json:"amount_minor"`
	Currency          string    `json:"currency"`
	SettlementRail    string    `json:"settlement_rail"`
	SettlementBatchID string    `json:"settlement_batch_id"`
	RequestedAt       time.Time `json:"requested_at"`
}
