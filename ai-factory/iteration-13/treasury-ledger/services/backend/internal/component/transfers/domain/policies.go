package domain

import (
	"time"

	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

// ProviderDispatchRequest carries the payment submission request produced by
// ProviderDispatchPolicy from a TransferCreated (within threshold) or TransferApproved event.
type ProviderDispatchRequest struct {
	TransferID               string
	SourceAccountID          string
	DestinationAccountID     string
	BeneficiaryName          string
	BeneficiaryAccountNumber string
	BeneficiaryRoutingNumber string
	AmountMinor              int64
	Currency                 string
	Reference                *string
	IdempotencyKey           string
}

// ShouldDispatchOnCreate returns true when a TransferCreated v2 event is within
// the approval threshold and may dispatch immediately to PaymentProviderGateway.
func ShouldDispatchOnCreate(ev eventsv2.TransferCreated) bool {
	return !ev.RequiresApproval
}

// PlanProviderDispatch maps a TransferCreated v2 event to an outbound provider request.
func PlanProviderDispatch(ev eventsv2.TransferCreated) ProviderDispatchRequest {
	return ProviderDispatchRequest{
		TransferID:               ev.TransferID,
		SourceAccountID:          ev.SourceAccountID,
		DestinationAccountID:     ev.DestinationAccountID,
		BeneficiaryName:          ev.BeneficiaryName,
		BeneficiaryAccountNumber: ev.BeneficiaryAccountNumber,
		BeneficiaryRoutingNumber: ev.BeneficiaryRoutingNumber,
		AmountMinor:              ev.AmountMinor,
		Currency:                 ev.Currency,
		Reference:                ev.Reference,
		IdempotencyKey:           ev.IdempotencyKey,
	}
}

// PlanProviderDispatchFromTransfer builds an outbound provider request from a
// reconstructed Transfer aggregate state (used when reacting to TransferApproved).
func PlanProviderDispatchFromTransfer(state Transfer) ProviderDispatchRequest {
	return ProviderDispatchRequest{
		TransferID:               state.ID,
		SourceAccountID:          state.SourceAccountID,
		DestinationAccountID:     state.DestinationAccountID,
		BeneficiaryName:          state.BeneficiaryName,
		BeneficiaryAccountNumber: state.BeneficiaryAccountNumber,
		BeneficiaryRoutingNumber: state.BeneficiaryRoutingNumber,
		AmountMinor:              state.AmountMinor,
		Currency:                 state.Currency,
		Reference:                state.Reference,
		IdempotencyKey:           state.IdempotencyKey,
	}
}

// PlanSubmitAfterDispatch creates the follow-up SubmitTransfer command.
func PlanSubmitAfterDispatch(transferID, providerRef string, submittedAt time.Time) SubmitTransfer {
	return SubmitTransfer{
		TransferID:  transferID,
		ProviderRef: providerRef,
		SubmittedAt: submittedAt,
	}
}
