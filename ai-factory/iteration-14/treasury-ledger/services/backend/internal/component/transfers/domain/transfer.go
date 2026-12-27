package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

// DefaultApprovalThresholdMinor is the default dual-control approval threshold in minor units.
const DefaultApprovalThresholdMinor int64 = 1_000_000

// Transfer lifecycle statuses.
const (
	StatusPendingApproval   = "pending_approval"
	StatusPendingSettlement = "pending_settlement"
	StatusRejected          = "rejected"
	StatusSettled           = "settled"
	StatusFailed            = "failed"
	StatusCancelled         = "cancelled"
	StatusCompleted         = "completed"
	StatusReversalPending   = "reversal_pending"
	StatusReversed          = "reversed"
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
	RequiresApproval         bool
	Status                   string
	ApprovedBy               string
	ApprovalReason           string
	ApprovedAt               *time.Time
	RejectedBy               string
	RejectionReason          string
	RejectedAt               *time.Time
	ProviderRef              string
	FailureReasonCode        string
	CancelledBy              string
	CancelReason             string
	JournalEntryID           string
	ReversedBy               string
	ReversalReason           string
	ReversedAt               *time.Time
	ReversalJournalEntryID   string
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
		return EvolveTransfer(state, eventsv2.UpcastTransferInitiatedV1ToV2(e))
	case eventsv2.TransferInitiated:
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
		state.RequiresApproval = e.RequiresApproval
		if e.RequiresApproval {
			state.Status = StatusPendingApproval
		} else {
			state.Status = StatusPendingSettlement
		}
		state.CreatedAt = e.InitiatedAt.UTC()
		state.UpdatedAt = e.InitiatedAt.UTC()
	case eventsv1.TransferApproved:
		state.Status = StatusPendingSettlement
		state.ApprovedBy = e.ApprovedBy
		state.ApprovalReason = e.Reason
		t := e.ApprovedAt.UTC()
		state.ApprovedAt = &t
		state.UpdatedAt = t
	case eventsv1.TransferRejected:
		state.Status = StatusRejected
		state.RejectedBy = e.RejectedBy
		state.RejectionReason = e.Reason
		t := e.RejectedAt.UTC()
		state.RejectedAt = &t
		state.UpdatedAt = t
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
	case eventsv1.TransferReversed:
		state.Status = StatusReversalPending
		state.ReversedBy = e.ReversedBy
		state.ReversalReason = e.Reason
		t := e.ReversedAt.UTC()
		state.ReversedAt = &t
		state.UpdatedAt = t
	case eventsv1.TransferReversalConfirmed:
		state.Status = StatusReversed
		state.ReversalJournalEntryID = e.ReversalJournalEntryID
		state.UpdatedAt = e.ConfirmedAt.UTC()
	case eventsv1.TransferBankDetailsErased:
		state.DestinationAccountNumber = ""
		state.DestinationRoutingNumber = ""
		state.BankDetailsErased = true
		state.UpdatedAt = e.ErasedAt.UTC()
	}
	return state
}
