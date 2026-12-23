package domain

import (
	"time"

	eventsv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
)

const (
	maxAccountHolderLength = 200
	maxAccountNumberLength = 64
	maxBankCodeLength      = 32
)

// Status is the transfer lifecycle state.
type Status string

const (
	StatusPending    Status = "pending"
	StatusProcessing Status = "processing"
	StatusSettled    Status = "settled"
	StatusFailed     Status = "failed"
)

// ProviderStatus is the normalized payment-provider callback outcome.
type ProviderStatus string

const (
	ProviderStatusProcessing ProviderStatus = "processing"
	ProviderStatusSettled    ProviderStatus = "settled"
	ProviderStatusFailed     ProviderStatus = "failed"
)

// Transfer is the aggregate state for a single transfer stream.
type Transfer struct {
	ID                       string
	CustomerID               string
	AmountMinor              int64
	Currency                 string
	SourceAccountHolder      string
	SourceAccountNumber      string
	SourceBankCode           string
	DestinationAccountHolder string
	DestinationAccountNumber string
	DestinationBankCode      string
	Status                   Status
	ProviderReference        string
	FailureCode              string
	ProviderEventID          string
	CreatedAt                time.Time
	UpdatedAt                time.Time
	SettledAt                time.Time
	FailedAt                 time.Time
	Version                  int64
}

// InitialTransfer creates an empty transfer state for a stream.
func InitialTransfer(id string) Transfer {
	return Transfer{ID: id}
}

// EvolveTransfer applies a domain event to the transfer state.
func EvolveTransfer(state Transfer, event any) Transfer {
	switch e := event.(type) {
	case eventsv1.TransferCreated:
		state.ID = e.TransferID
		state.CustomerID = e.CustomerID
		state.AmountMinor = e.AmountMinor
		state.Currency = e.Currency
		state.SourceAccountHolder = e.SourceAccountHolder
		state.SourceAccountNumber = e.SourceAccountNumber
		state.SourceBankCode = e.SourceBankCode
		state.DestinationAccountHolder = e.DestinationAccountHolder
		state.DestinationAccountNumber = e.DestinationAccountNumber
		state.DestinationBankCode = e.DestinationBankCode
		state.Status = StatusPending
		state.CreatedAt = e.CreatedAt
		state.UpdatedAt = e.CreatedAt
	case eventsv1.TransferProcessing:
		state.Status = StatusProcessing
		state.ProviderReference = e.ProviderReference
		state.ProviderEventID = e.ProviderEventID
		state.UpdatedAt = e.OccurredAt
	case eventsv1.TransferSettled:
		state.Status = StatusSettled
		state.ProviderReference = e.ProviderReference
		state.ProviderEventID = e.ProviderEventID
		state.SettledAt = e.SettledAt
		state.UpdatedAt = e.SettledAt
	case eventsv1.TransferFailed:
		state.Status = StatusFailed
		state.ProviderReference = e.ProviderReference
		state.FailureCode = e.FailureCode
		state.ProviderEventID = e.ProviderEventID
		state.FailedAt = e.FailedAt
		state.UpdatedAt = e.FailedAt
	}
	state.Version++
	return state
}
