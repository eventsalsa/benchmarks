package v1

import "time"

// TransferSettled records successful provider settlement of a transfer.
type TransferSettled struct {
	TransferID           string    `json:"transfer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountMinor          int64     `json:"amount_minor"`
	Currency             string    `json:"currency"`
	ProviderRef          string    `json:"provider_ref"`
	SettledAt            time.Time `json:"settled_at"`
}
