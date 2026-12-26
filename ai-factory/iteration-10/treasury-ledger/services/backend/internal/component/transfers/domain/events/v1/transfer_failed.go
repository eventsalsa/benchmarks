package v1

import (
	"time"
	"uuid"
)

type TransferFailed struct {
	TransferID uuid.UUID `json:"transfer_id"`
	CustomerID uuid.UUID `json:"customer_id"`
	Reason     string    `json:"reason"`
	FailedAt   time.Time `json:"failed_at"`
}
