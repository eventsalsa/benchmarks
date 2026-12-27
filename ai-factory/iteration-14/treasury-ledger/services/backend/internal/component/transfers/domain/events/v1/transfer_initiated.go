package v1

import "time"

// TransferInitiated records the creation of a new treasury transfer.
// DestinationAccountNumber and DestinationRoutingNumber are encrypted at rest
// with an erasable subject-scoped DEK keyed by TransferID.
type TransferInitiated struct {
	TransferID               string    `json:"transfer_id"`
	SourceAccountID          string    `json:"source_account_id"`
	DestinationAccountID     string    `json:"destination_account_id"`
	DestinationAccountNumber string    `json:"destination_account_number"`
	DestinationRoutingNumber string    `json:"destination_routing_number"`
	DestinationAccountLast4  string    `json:"destination_account_last4"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	IdempotencyKey           string    `json:"idempotency_key"`
	InitiatedBy              string    `json:"initiated_by"`
	InitiatedAt              time.Time `json:"initiated_at"`
}
