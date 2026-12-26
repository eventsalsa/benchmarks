package v1

import (
	"time"
	"uuid"
)

// TransferInitiated records the creation of a new outbound treasury transfer.
// Sensitive banking fields are encrypted at rest by the infrastructure codec.
type TransferInitiated struct {
	TransferID           uuid.UUID `json:"transfer_id"`
	SourceAccountID      uuid.UUID `json:"source_account_id"`
	DestinationAccountID uuid.UUID `json:"destination_account_id"`
	AmountCents          int64     `json:"amount_cents"`
	Currency             string    `json:"currency"`
	AccountNumber        string    `json:"account_number"`
	RoutingNumber        string    `json:"routing_number"`
	IdempotencyKey       string    `json:"idempotency_key"`
	InitiatedAt          time.Time `json:"initiated_at"`
}
