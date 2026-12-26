package v1

import "time"

// TransferInitiated records the creation of a pending treasury transfer.
// AccountNumber and RoutingNumber are protected by rotatable envelope encryption
// at the persistence layer.
type TransferInitiated struct {
	TransferID           string    `json:"transfer_id"`
	SourceAccountID      string    `json:"source_account_id"`
	DestinationAccountID string    `json:"destination_account_id"`
	AmountCents          int64     `json:"amount_cents"`
	Currency             string    `json:"currency"`
	AccountNumber        string    `json:"account_number"`
	RoutingNumber        string    `json:"routing_number"`
	ExternalReference    string    `json:"external_reference"`
	InitiatedAt          time.Time `json:"initiated_at"`
}
