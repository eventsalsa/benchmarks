// Package domain contains the pure Transfers aggregate, commands, policies,
// and business invariants with zero infrastructure dependencies.
package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

// TransferStatus captures the lifecycle state of a Transfer aggregate.
type TransferStatus string

const (
	StatusNone            TransferStatus = ""
	StatusPendingApproval TransferStatus = "pending_approval"
	StatusPending         TransferStatus = "pending"
	StatusRejected        TransferStatus = "rejected"
	StatusSubmitted       TransferStatus = "submitted"
	StatusSettled         TransferStatus = "settled"
	StatusReversed        TransferStatus = "reversed"
	StatusFailed          TransferStatus = "failed"
	StatusCancelled       TransferStatus = "cancelled"
)

// Transfer is the event-sourced aggregate root for treasury transfer instructions.
type Transfer struct {
	ID                       string
	SourceAccountID          string
	DestinationAccountID     string
	BeneficiaryName          string
	BeneficiaryAccountNumber string
	BeneficiaryRoutingNumber string
	AmountMinor              int64
	Currency                 string
	Reference                *string
	IdempotencyKey           string
	CreatedBy                string
	RequiresApproval         bool
	ApprovedBy               string
	ApprovalReason           *string
	ApprovedAt               time.Time
	RejectedBy               string
	RejectionReason          *string
	RejectedAt               time.Time
	ReversedBy               string
	ReversalReason           string
	ReversedAt               time.Time
	Status                   TransferStatus
	ProviderRef              string
	FailureReason            string
	CancelReason             string
	CreatedAt                time.Time
	UpdatedAt                time.Time
	Exists                   bool
}

// InitialTransfer returns the initial empty Transfer state for a stream ID.
func InitialTransfer(id string) Transfer {
	return Transfer{ID: id}
}

// EvolveTransfer applies a committed domain event to produce the next Transfer state.
func EvolveTransfer(state Transfer, event any) Transfer {
	switch ev := event.(type) {
	case eventsv1.TransferCreated:
		state.ID = ev.TransferID
		state.SourceAccountID = ev.SourceAccountID
		state.DestinationAccountID = ev.DestinationAccountID
		state.BeneficiaryName = ev.BeneficiaryName
		state.BeneficiaryAccountNumber = ev.BeneficiaryAccountNumber
		state.BeneficiaryRoutingNumber = ev.BeneficiaryRoutingNumber
		state.AmountMinor = ev.AmountMinor
		state.Currency = ev.Currency
		if ev.Reference != nil {
			ref := *ev.Reference
			state.Reference = &ref
		}
		state.IdempotencyKey = ev.IdempotencyKey
		state.CreatedBy = ev.CreatedBy
		state.RequiresApproval = false
		state.Status = StatusPending
		state.CreatedAt = ev.CreatedAt
		state.UpdatedAt = ev.CreatedAt
		state.Exists = true
	case *eventsv1.TransferCreated:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv2.TransferCreated:
		state.ID = ev.TransferID
		state.SourceAccountID = ev.SourceAccountID
		state.DestinationAccountID = ev.DestinationAccountID
		state.BeneficiaryName = ev.BeneficiaryName
		state.BeneficiaryAccountNumber = ev.BeneficiaryAccountNumber
		state.BeneficiaryRoutingNumber = ev.BeneficiaryRoutingNumber
		state.AmountMinor = ev.AmountMinor
		state.Currency = ev.Currency
		if ev.Reference != nil {
			ref := *ev.Reference
			state.Reference = &ref
		}
		state.IdempotencyKey = ev.IdempotencyKey
		state.CreatedBy = ev.CreatedBy
		state.RequiresApproval = ev.RequiresApproval
		if ev.RequiresApproval {
			state.Status = StatusPendingApproval
		} else {
			state.Status = StatusPending
		}
		state.CreatedAt = ev.CreatedAt
		state.UpdatedAt = ev.CreatedAt
		state.Exists = true
	case *eventsv2.TransferCreated:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv1.TransferApproved:
		state.Status = StatusPending
		state.ApprovedBy = ev.ApprovedBy
		if ev.Reason != nil {
			r := *ev.Reason
			state.ApprovalReason = &r
		}
		state.ApprovedAt = ev.ApprovedAt
		state.UpdatedAt = ev.ApprovedAt
	case *eventsv1.TransferApproved:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv1.TransferRejected:
		state.Status = StatusRejected
		state.RejectedBy = ev.RejectedBy
		if ev.Reason != nil {
			r := *ev.Reason
			state.RejectionReason = &r
		}
		state.RejectedAt = ev.RejectedAt
		state.UpdatedAt = ev.RejectedAt
	case *eventsv1.TransferRejected:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv1.TransferSubmitted:
		state.Status = StatusSubmitted
		state.ProviderRef = ev.ProviderRef
		state.UpdatedAt = ev.SubmittedAt
	case *eventsv1.TransferSubmitted:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv1.TransferSettled:
		state.Status = StatusSettled
		state.ProviderRef = ev.ProviderRef
		state.UpdatedAt = ev.SettledAt
	case *eventsv1.TransferSettled:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv1.TransferReversed:
		state.Status = StatusReversed
		state.ReversedBy = ev.ReversedBy
		state.ReversalReason = ev.Reason
		state.ReversedAt = ev.ReversedAt
		state.UpdatedAt = ev.ReversedAt
	case *eventsv1.TransferReversed:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv1.TransferFailed:
		state.Status = StatusFailed
		state.FailureReason = ev.Reason
		state.UpdatedAt = ev.FailedAt
	case *eventsv1.TransferFailed:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	case eventsv1.TransferCancelled:
		state.Status = StatusCancelled
		state.CancelReason = ev.Reason
		state.UpdatedAt = ev.CancelledAt
	case *eventsv1.TransferCancelled:
		if ev != nil {
			return EvolveTransfer(state, *ev)
		}
	}
	return state
}
