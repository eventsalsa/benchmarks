package v2

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// TransferInitiated records the creation of a new treasury transfer (v2).
// DestinationAccountNumber and DestinationRoutingNumber remain encrypted at rest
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
	RequiresApproval         bool      `json:"requires_approval"`
	InitiatedAt              time.Time `json:"initiated_at"`
}

// UpcastTransferInitiatedV1ToV2 upcasts a historical Release 1 TransferInitiated v1
// event to v2 with RequiresApproval defaulting to false. Decryption executes prior to upcasting.
func UpcastTransferInitiatedV1ToV2(old eventsv1.TransferInitiated) TransferInitiated {
	return TransferInitiated{
		TransferID:               old.TransferID,
		SourceAccountID:          old.SourceAccountID,
		DestinationAccountID:     old.DestinationAccountID,
		DestinationAccountNumber: old.DestinationAccountNumber,
		DestinationRoutingNumber: old.DestinationRoutingNumber,
		DestinationAccountLast4:  old.DestinationAccountLast4,
		AmountMinor:              old.AmountMinor,
		Currency:                 old.Currency,
		IdempotencyKey:           old.IdempotencyKey,
		InitiatedBy:              old.InitiatedBy,
		RequiresApproval:         false,
		InitiatedAt:              old.InitiatedAt,
	}
}
