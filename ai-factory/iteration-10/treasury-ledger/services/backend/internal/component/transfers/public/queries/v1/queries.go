package v1

import "time"

type GetTransfer struct {
	TransferID string
}

type ListTransfers struct {
	AccountNumber string
	CustomerID    string
	Status        string
	Limit         int
}

type GetTransferAuditLog struct {
	TransferID string
}

type TransferSummary struct {
	TransferID               string
	CustomerID               string
	SourceAccountID          string
	DestinationAccountID     string
	AmountMinor              int64
	Currency                 string
	Status                   string
	ProviderReference        string
	FailureReason            string
	CancelReason             string
	BeneficiaryName          string
	BeneficiaryAccountNumber string
	BeneficiaryRoutingNumber string
	BankingDetailsErased     bool
	SettlementNotified       bool
	InitiatedAt              time.Time
	SubmittedAt              *time.Time
	SettledAt                *time.Time
	FailedAt                 *time.Time
	CancelledAt              *time.Time
	ErasedAt                 *time.Time
	UpdatedAt                time.Time
}

type AuditLogEntry struct {
	ID         int64
	TransferID string
	EventType  string
	Detail     string
	OccurredAt time.Time
}
