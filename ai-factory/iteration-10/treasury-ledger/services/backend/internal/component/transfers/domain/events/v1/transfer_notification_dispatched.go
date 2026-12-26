package v1

import (
	"time"
	"uuid"
)

type TransferNotificationDispatched struct {
	TransferID       uuid.UUID `json:"transfer_id"`
	CustomerID       uuid.UUID `json:"customer_id"`
	NotificationKind string    `json:"notification_kind"`
	DispatchedAt     time.Time `json:"dispatched_at"`
}
