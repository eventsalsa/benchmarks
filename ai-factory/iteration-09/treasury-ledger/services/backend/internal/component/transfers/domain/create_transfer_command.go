package domain

import "time"

// CreateTransfer is the domain command that creates a pending transfer.
type CreateTransfer struct {
	TransferID               string
	CustomerID               string
	AmountMinor              int64
	Currency                 string
	SourceAccountHolder      string
	SourceAccountNumber      string
	SourceBankCode           string
	DestinationAccountHolder string
	DestinationAccountNumber string
	DestinationBankCode      string
	CreatedAt                time.Time
}
