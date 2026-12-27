package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/shared/money"
)

// CreateTransfer instructs creation of a new transfer.
// Transfers with AmountMinor strictly greater than ApprovalThresholdMinor
// emit RequiresApproval = true and start in pending_approval.
type CreateTransfer struct {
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
	CreatedBy                string
	CreatedAt                time.Time
	ApprovalThresholdMinor   int64
}

// ApproveTransfer approves a transfer in pending_approval (four-eyes required).
type ApproveTransfer struct {
	TransferID string
	ApprovedBy string
	Reason     *string
	ApprovedAt time.Time
}

// RejectTransfer rejects a transfer in pending_approval (four-eyes required).
type RejectTransfer struct {
	TransferID string
	RejectedBy string
	Reason     *string
	RejectedAt time.Time
}

// SubmitTransfer records that a pending transfer was submitted to the payment provider.
// Internal policy-only command (not exposed in public/commands/).
type SubmitTransfer struct {
	TransferID  string
	ProviderRef string
	SubmittedAt time.Time
}

// SettleTransfer records a confirmed settlement callback from the payment provider.
type SettleTransfer struct {
	TransferID  string
	AmountMinor int64
	Currency    string
	ProviderRef string
	SettledAt   time.Time
}

// ReverseTransfer reverses a settled transfer (idempotent when already reversed).
type ReverseTransfer struct {
	TransferID string
	ReversedBy string
	Reason     string
	ReversedAt time.Time
}

// FailTransfer records a payment provider failure callback.
type FailTransfer struct {
	TransferID string
	Reason     string
	FailedAt   time.Time
}

// CancelTransfer cancels a pending or pending_approval transfer prior to submission.
type CancelTransfer struct {
	TransferID  string
	Reason      string
	CancelledAt time.Time
}

// DecideCreateTransfer validates and creates a Transfer (emitting TransferCreated v2).
func DecideCreateTransfer(state Transfer, cmd CreateTransfer) ([]any, error) {
	if state.Exists {
		return nil, ErrDuplicateIdempotencyKey
	}
	if cmd.ApprovalThresholdMinor < 0 ||
		strings.TrimSpace(cmd.TransferID) == "" ||
		strings.TrimSpace(cmd.SourceAccountID) == "" ||
		strings.TrimSpace(cmd.DestinationAccountID) == "" ||
		cmd.SourceAccountID == cmd.DestinationAccountID ||
		cmd.AmountMinor <= 0 ||
		!money.IsValidCurrency(cmd.Currency) ||
		strings.TrimSpace(cmd.BeneficiaryName) == "" ||
		strings.TrimSpace(cmd.BeneficiaryAccountNumber) == "" ||
		strings.TrimSpace(cmd.BeneficiaryRoutingNumber) == "" ||
		strings.TrimSpace(cmd.IdempotencyKey) == "" ||
		strings.TrimSpace(cmd.CreatedBy) == "" ||
		cmd.CreatedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	var ref *string
	if cmd.Reference != nil {
		trimmed := strings.TrimSpace(*cmd.Reference)
		if trimmed != "" {
			ref = &trimmed
		}
	}
	return []any{eventsv2.TransferCreated{
		TransferID:               strings.TrimSpace(cmd.TransferID),
		SourceAccountID:          strings.TrimSpace(cmd.SourceAccountID),
		DestinationAccountID:     strings.TrimSpace(cmd.DestinationAccountID),
		BeneficiaryName:          strings.TrimSpace(cmd.BeneficiaryName),
		BeneficiaryAccountNumber: strings.TrimSpace(cmd.BeneficiaryAccountNumber),
		BeneficiaryRoutingNumber: strings.TrimSpace(cmd.BeneficiaryRoutingNumber),
		AmountMinor:              cmd.AmountMinor,
		Currency:                 cmd.Currency,
		Reference:                ref,
		IdempotencyKey:           strings.TrimSpace(cmd.IdempotencyKey),
		CreatedBy:                strings.TrimSpace(cmd.CreatedBy),
		CreatedAt:                cmd.CreatedAt.UTC(),
		RequiresApproval:         cmd.AmountMinor > cmd.ApprovalThresholdMinor,
	}}, nil
}

// DecideApproveTransfer approves a transfer pending dual-control approval.
func DecideApproveTransfer(state Transfer, cmd ApproveTransfer) ([]any, error) {
	if !state.Exists {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusPendingApproval {
		return nil, ErrTransferNotPendingApproval
	}
	approvedBy := strings.TrimSpace(cmd.ApprovedBy)
	if approvedBy == "" || cmd.ApprovedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	if approvedBy == state.CreatedBy {
		return nil, ErrSelfApprovalForbidden
	}
	return []any{eventsv1.TransferApproved{
		TransferID: state.ID,
		ApprovedBy: approvedBy,
		Reason:     trimOptionalString(cmd.Reason),
		ApprovedAt: cmd.ApprovedAt.UTC(),
	}}, nil
}

// DecideRejectTransfer rejects a transfer pending dual-control approval.
func DecideRejectTransfer(state Transfer, cmd RejectTransfer) ([]any, error) {
	if !state.Exists {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusPendingApproval {
		return nil, ErrTransferNotPendingApproval
	}
	rejectedBy := strings.TrimSpace(cmd.RejectedBy)
	if rejectedBy == "" || cmd.RejectedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	if rejectedBy == state.CreatedBy {
		return nil, ErrSelfApprovalForbidden
	}
	return []any{eventsv1.TransferRejected{
		TransferID: state.ID,
		RejectedBy: rejectedBy,
		Reason:     trimOptionalString(cmd.Reason),
		RejectedAt: cmd.RejectedAt.UTC(),
	}}, nil
}

// DecideSubmitTransfer transitions a pending transfer to submitted.
func DecideSubmitTransfer(state Transfer, cmd SubmitTransfer) ([]any, error) {
	if !state.Exists {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusPending {
		return nil, ErrTransferNotPending
	}
	if strings.TrimSpace(cmd.ProviderRef) == "" || cmd.SubmittedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	return []any{eventsv1.TransferSubmitted{
		TransferID:  state.ID,
		ProviderRef: strings.TrimSpace(cmd.ProviderRef),
		SubmittedAt: cmd.SubmittedAt.UTC(),
	}}, nil
}

// DecideSettleTransfer settles a pending or submitted transfer, returning an
// idempotent no-op for duplicate matching settlement callbacks.
func DecideSettleTransfer(state Transfer, cmd SettleTransfer) ([]any, error) {
	if !state.Exists {
		return nil, ErrTransferNotFound
	}
	if state.Status == StatusPendingApproval ||
		state.Status == StatusRejected ||
		state.Status == StatusFailed ||
		state.Status == StatusCancelled ||
		state.Status == StatusReversed {
		return nil, ErrTransferNotSettleable
	}
	if cmd.AmountMinor != state.AmountMinor || cmd.Currency != state.Currency {
		return nil, ErrAmountOrCurrencyMismatch
	}
	if state.Status == StatusSettled {
		if cmd.ProviderRef == state.ProviderRef {
			return nil, nil // idempotent no-op
		}
		return nil, ErrTransferNotSettleable
	}
	if strings.TrimSpace(cmd.ProviderRef) == "" || cmd.SettledAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	return []any{eventsv1.TransferSettled{
		TransferID:           state.ID,
		SourceAccountID:      state.SourceAccountID,
		DestinationAccountID: state.DestinationAccountID,
		AmountMinor:          state.AmountMinor,
		Currency:             state.Currency,
		ProviderRef:          strings.TrimSpace(cmd.ProviderRef),
		SettledAt:            cmd.SettledAt.UTC(),
	}}, nil
}

// DecideReverseTransfer reverses a settled transfer. Already-reversed transfers
// return an idempotent no-op (zero events).
func DecideReverseTransfer(state Transfer, cmd ReverseTransfer) ([]any, error) {
	if !state.Exists {
		return nil, ErrTransferNotFound
	}
	reversedBy := strings.TrimSpace(cmd.ReversedBy)
	reason := strings.TrimSpace(cmd.Reason)
	if reversedBy == "" || reason == "" || cmd.ReversedAt.IsZero() {
		return nil, ErrInvalidReversalRequest
	}
	if state.Status == StatusReversed {
		return nil, nil // idempotent no-op
	}
	if state.Status != StatusSettled {
		return nil, ErrTransferNotReversible
	}
	return []any{eventsv1.TransferReversed{
		TransferID:           state.ID,
		SourceAccountID:      state.SourceAccountID,
		DestinationAccountID: state.DestinationAccountID,
		AmountMinor:          state.AmountMinor,
		Currency:             state.Currency,
		ProviderRef:          state.ProviderRef,
		ReversedBy:           reversedBy,
		Reason:               reason,
		ReversedAt:           cmd.ReversedAt.UTC(),
	}}, nil
}

// DecideFailTransfer marks a non-finalized transfer as failed.
// Duplicate identical failure callbacks are treated as idempotent no-ops.
func DecideFailTransfer(state Transfer, cmd FailTransfer) ([]any, error) {
	if !state.Exists {
		return nil, ErrTransferNotFound
	}
	reason := strings.TrimSpace(cmd.Reason)
	if state.Status == StatusFailed && state.FailureReason == reason {
		return nil, nil // idempotent no-op for identical failure callback
	}
	if state.Status == StatusSettled ||
		state.Status == StatusReversed ||
		state.Status == StatusRejected ||
		state.Status == StatusFailed ||
		state.Status == StatusCancelled {
		return nil, ErrTransferAlreadyFinalized
	}
	if reason == "" || cmd.FailedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	return []any{eventsv1.TransferFailed{
		TransferID: state.ID,
		Reason:     reason,
		FailedAt:   cmd.FailedAt.UTC(),
	}}, nil
}

// DecideCancelTransfer cancels a pending or pending_approval transfer.
func DecideCancelTransfer(state Transfer, cmd CancelTransfer) ([]any, error) {
	if !state.Exists {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusPending && state.Status != StatusPendingApproval {
		return nil, ErrTransferNotCancellable
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || cmd.CancelledAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	return []any{eventsv1.TransferCancelled{
		TransferID:  state.ID,
		Reason:      reason,
		CancelledAt: cmd.CancelledAt.UTC(),
	}}, nil
}

func trimOptionalString(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
