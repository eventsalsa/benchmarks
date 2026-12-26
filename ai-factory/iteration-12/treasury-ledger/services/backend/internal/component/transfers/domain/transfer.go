package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// TransferStatus represents the lifecycle state of a treasury transfer.
type TransferStatus string

const (
	StatusNone    TransferStatus = ""
	StatusPending TransferStatus = "pending"
	StatusSettled TransferStatus = "settled"
	StatusFailed  TransferStatus = "failed"
)

// Transfer is the aggregate state for a treasury transfer.
type Transfer struct {
	ID                   string
	SourceAccountID      string
	DestinationAccountID string
	AmountCents          int64
	Currency             string
	AccountNumber        string
	RoutingNumber        string
	ExternalReference    string
	Status               TransferStatus
	ProviderEventID      string
	FailureReason        string
	InitiatedAt          time.Time
	SettledAt            time.Time
	FailedAt             time.Time
}

// InitialTransfer returns the empty initial state for a Transfer aggregate stream.
func InitialTransfer(id string) Transfer {
	return Transfer{ID: id}
}

// EvolveTransfer folds a domain event into the Transfer aggregate state.
func EvolveTransfer(state Transfer, event any) Transfer {
	switch ev := event.(type) {
	case eventsv1.TransferInitiated:
		state.ID = ev.TransferID
		state.SourceAccountID = ev.SourceAccountID
		state.DestinationAccountID = ev.DestinationAccountID
		state.AmountCents = ev.AmountCents
		state.Currency = ev.Currency
		state.AccountNumber = ev.AccountNumber
		state.RoutingNumber = ev.RoutingNumber
		state.ExternalReference = ev.ExternalReference
		state.Status = StatusPending
		state.InitiatedAt = ev.InitiatedAt.UTC()
	case eventsv1.TransferSettled:
		state.Status = StatusSettled
		state.ProviderEventID = ev.ProviderEventID
		state.SettledAt = ev.SettledAt.UTC()
	case eventsv1.TransferFailed:
		state.Status = StatusFailed
		state.ProviderEventID = ev.ProviderEventID
		state.FailureReason = ev.Reason
		state.FailedAt = ev.FailedAt.UTC()
	}
	return state
}
