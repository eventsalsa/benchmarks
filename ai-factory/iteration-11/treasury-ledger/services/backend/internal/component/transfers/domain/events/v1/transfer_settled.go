package v1

import (
	"time"
	"uuid"
)

// TransferSettled records confirmation from the payment provider that a transfer settled.
type TransferSettled struct {
	TransferID           uuid.UUID `json:"transfer_id"`
	SourceAccountID      uuid.UUID `json:"source_account_id"`
	DestinationAccountID uuid.UUID `json:"destination_account_id"`
	AmountCents          int64     `json:"amount_cents"`
	Currency             string    `json:"currency"`
	ProviderReference    string    `json:"provider_reference"`
	SettledAt            time.Time `json:"settled_at"`
}
