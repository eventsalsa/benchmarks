package v1

import "time"

type InitiateTransfer struct {
	TransferID               string
	CustomerID               string
	SourceAccountID          string
	DestinationAccountID     string
	AmountMinor              int64
	Currency                 string
	BeneficiaryName          string
	BeneficiaryAccountNumber string
	BeneficiaryRoutingNumber string
	IdempotencyKey           string
	InitiatedAt              time.Time
}

type MarkTransferSubmitted struct {
	TransferID        string
	ProviderReference string
	SubmittedAt       time.Time
}

type CancelTransfer struct {
	TransferID  string
	Reason      string
	CancelledAt time.Time
}

type RecordProviderSettlement struct {
	TransferID        string
	ProviderReference string
	SettlementRail    string
	SettlementBatchID string
	SettledAt         time.Time
}

type RecordProviderFailure struct {
	TransferID string
	Reason     string
	FailedAt   time.Time
}

type NotifyCustomerOfSettlement struct {
	TransferID   string
	DispatchedAt time.Time
}

type EraseTransferBankingDetails struct {
	TransferID string
	ErasedAt   time.Time
}
