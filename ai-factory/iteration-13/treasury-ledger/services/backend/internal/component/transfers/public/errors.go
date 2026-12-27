package public

import "errors"

var (
	ErrInvalidTransferRequest     = errors.New("invalid transfer request")
	ErrDuplicateIdempotencyKey    = errors.New("duplicate idempotency key")
	ErrTransferNotFound           = errors.New("transfer not found")
	ErrTransferNotSettleable      = errors.New("transfer not settleable")
	ErrAmountOrCurrencyMismatch   = errors.New("amount or currency mismatch")
	ErrTransferAlreadyFinalized   = errors.New("transfer already finalized")
	ErrTransferNotCancellable     = errors.New("transfer not cancellable")
	ErrTransferNotPendingApproval = errors.New("transfer not pending approval")
	ErrSelfApprovalForbidden      = errors.New("self-approval forbidden")
	ErrInvalidReversalRequest     = errors.New("invalid reversal request")
	ErrTransferNotReversible      = errors.New("transfer not reversible")
)
