package v1

import "time"

// TransferReversed is emitted when a treasury_approver reverses a settled transfer.
// Sensitive banking numbers are intentionally omitted.
type TransferReversed struct {
	TransferID           string    `json:"transfer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountMinor          int64     `json:"amount_minor"`
	Currency             string    `json:"currency"`
	ProviderRef          string    `json:"provider_ref"`
	ReversedBy           string    `json:"reversed_by"`
	Reason               string    `json:"reason"`
	ReversedAt           time.Time `json:"reversed_at"`
}
