// Package v1 contains version 1 public queries for the transfers context.
package v1

import "time"

// GetTransfer reads a transfer summary by identifier.
type GetTransfer struct {
	TransferID string
}

// TransferSummary is the customer-facing transfer read model.
type TransferSummary struct {
	TransferID              string
	CustomerID              string
	Status                  string
	AmountMinor             int64
	Currency                string
	SourceAccountLast4      string
	DestinationAccountLast4 string
	ProviderReference       *string
	FailureCode             *string
	CreatedAt               time.Time
	UpdatedAt               time.Time
	SettledAt               *time.Time
	FailedAt                *time.Time
}
