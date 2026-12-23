package messaging

import "time"

// TemplateTransferSettled is the customer notification template identifier.
const TemplateTransferSettled = "transfer_settled"

// SettlementNotificationRequested is the internal notification trigger payload.
type SettlementNotificationRequested struct {
	NotificationID string    `json:"notification_id"`
	TransferID     string    `json:"transfer_id"`
	CustomerID     string    `json:"customer_id"`
	Template       string    `json:"template"`
	AmountMinor    int64     `json:"amount_minor"`
	Currency       string    `json:"currency"`
	SettledAt      time.Time `json:"settled_at"`
}
