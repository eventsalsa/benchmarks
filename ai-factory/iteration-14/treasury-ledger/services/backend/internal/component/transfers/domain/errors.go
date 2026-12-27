package domain

import "errors"

// Exported business refusal sentinel errors for the transfers bounded context.
var (
	ErrInvalidTransferRequest     = errors.New("invalid transfer request")
	ErrDuplicateIdempotencyKey    = errors.New("duplicate idempotency key")
	ErrTransferNotFound           = errors.New("transfer not found")
	ErrTransferNotPendingApproval = errors.New("transfer not pending approval")
	ErrSelfApprovalForbidden      = errors.New("self-approval forbidden")
	ErrSettlementStateConflict    = errors.New("settlement state conflict")
	ErrSettlementMismatch         = errors.New("settlement amount or currency mismatch")
	ErrTransferAlreadyFinalized   = errors.New("transfer already finalized")
	ErrTransferNotSettled         = errors.New("transfer not settled")
	ErrPostingMismatch            = errors.New("posting mismatch")
	ErrInvalidReversalRequest     = errors.New("invalid reversal request")
	ErrTransferNotReversible      = errors.New("transfer not reversible")
	ErrReversalStateConflict      = errors.New("reversal state conflict")
	ErrTransferNotPendingReversal = errors.New("transfer not pending reversal")
)
