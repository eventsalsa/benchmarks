package v1

import (
	"time"
	"uuid"
)

type ComplianceReviewCompleted struct {
	EntryID     uuid.UUID `json:"entry_id"`
	TransferID  uuid.UUID `json:"transfer_id"`
	Decision    string    `json:"decision"`
	Notes       string    `json:"notes"`
	CompletedAt time.Time `json:"completed_at"`
}
