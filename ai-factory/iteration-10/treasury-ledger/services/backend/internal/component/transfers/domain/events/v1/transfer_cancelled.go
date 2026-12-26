package v1

import (
	"time"
	"uuid"
)

type TransferCancelled struct {
	TransferID  uuid.UUID `json:"transfer_id"`
	Reason      string    `json:"reason"`
	CancelledAt time.Time `json:"cancelled_at"`
}
