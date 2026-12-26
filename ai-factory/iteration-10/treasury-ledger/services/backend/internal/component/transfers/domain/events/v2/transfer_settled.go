package v2

import (
	"time"
	"uuid"
)

type TransferSettled struct {
	TransferID           uuid.UUID `json:"transfer_id"`
	CustomerID           uuid.UUID `json:"customer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountMinor          int64     `json:"amount_minor"`
	Currency             string    `json:"currency"`
	ProviderReference    string    `json:"provider_reference"`
	SettlementRail       string    `json:"settlement_rail"`
	SettlementBatchID    string    `json:"settlement_batch_id"`
	SettledAt            time.Time `json:"settled_at"`
}
