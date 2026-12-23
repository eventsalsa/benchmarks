// Package v1 contains version 1 public commands for the transfers context.
package v1

import "time"

// CreateTransfer requests creation of a pending transfer.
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
