package v1

import "time"

// TransferSettled records confirmation of settlement from the payment provider.
// It carries only non-sensitive settlement fields.
type TransferSettled struct {
	TransferID           string    `json:"transfer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountCents          int64     `json:"amount_cents"`
	Currency             string    `json:"currency"`
	ProviderEventID      string    `json:"provider_event_id"`
	SettledAt            time.Time `json:"settled_at"`
}
