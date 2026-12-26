package domain

import "time"

// InitiateTransfer requests creation of a new pending treasury transfer.
type InitiateTransfer struct {
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountCents          int64
	Currency             string
	AccountNumber        string
	RoutingNumber        string
	ExternalReference    string
	InitiatedAt          time.Time
}

// RecordSettlement records a signed payment-provider settlement callback.
type RecordSettlement struct {
	TransferID      string
	ProviderEventID string
	SettledAt       time.Time
}

// RecordTransferFailure records a signed payment-provider failure callback.
type RecordTransferFailure struct {
	TransferID      string
	ProviderEventID string
	Reason          string
	FailedAt        time.Time
}
