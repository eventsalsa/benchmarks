package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// Transfer lifecycle statuses.
const (
	StatusPendingSettlement = "pending_settlement"
	StatusSettled           = "settled"
	StatusFailed            = "failed"
	StatusCancelled         = "cancelled"
	StatusCompleted         = "completed"
)

// Transfer holds the reconstructed state of a Transfer aggregate.
type Transfer struct {
	ID                       string
	SourceAccountID          string
	DestinationAccountID     string
	DestinationAccountNumber string
	DestinationRoutingNumber string
	DestinationAccountLast4  string
	AmountMinor              int64
	Currency                 string
	IdempotencyKey           string
	InitiatedBy              string
	Status                   string
	ProviderRef              string
	FailureReasonCode        string
	CancelledBy              string
	CancelReason             string
	JournalEntryID           string
	BankDetailsErased        bool
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

// InitialTransfer returns the empty initial state for a Transfer stream.
func InitialTransfer(id string) Transfer {
	return Transfer{ID: id}
}

// EvolveTransfer applies one domain event to produce the next Transfer state.
func EvolveTransfer(state Transfer, ev any) Transfer {
	switch e := ev.(type) {
	case eventsv1.TransferInitiated:
		state.ID = e.TransferID
		state.SourceAccountID = e.SourceAccountID
		state.DestinationAccountID = e.DestinationAccountID
		state.DestinationAccountNumber = e.DestinationAccountNumber
		state.DestinationRoutingNumber = e.DestinationRoutingNumber
		state.DestinationAccountLast4 = e.DestinationAccountLast4
		state.AmountMinor = e.AmountMinor
		state.Currency = e.Currency
		state.IdempotencyKey = e.IdempotencyKey
		state.InitiatedBy = e.InitiatedBy
		state.Status = StatusPendingSettlement
		state.CreatedAt = e.InitiatedAt.UTC()
		state.UpdatedAt = e.InitiatedAt.UTC()
	case eventsv1.TransferSettled:
		state.Status = StatusSettled
		state.ProviderRef = e.ProviderRef
		state.UpdatedAt = e.SettledAt.UTC()
	case eventsv1.TransferFailed:
		state.Status = StatusFailed
		state.ProviderRef = e.ProviderRef
		state.FailureReasonCode = e.ReasonCode
		state.UpdatedAt = e.FailedAt.UTC()
	case eventsv1.TransferCancelled:
		state.Status = StatusCancelled
		state.CancelledBy = e.CancelledBy
		state.CancelReason = e.Reason
		state.UpdatedAt = e.CancelledAt.UTC()
	case eventsv1.TransferPostingConfirmed:
		state.Status = StatusCompleted
		state.JournalEntryID = e.JournalEntryID
		state.UpdatedAt = e.ConfirmedAt.UTC()
	case eventsv1.TransferBankDetailsErased:
		state.DestinationAccountNumber = ""
		state.DestinationRoutingNumber = ""
		state.BankDetailsErased = true
		state.UpdatedAt = e.ErasedAt.UTC()
	}
	return state
}
