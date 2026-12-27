package domain

import "errors"

var (
	// ErrInvalidTransferRequest indicates a missing or invalid CreateTransfer field.
	ErrInvalidTransferRequest = errors.New("invalid transfer request")
	// ErrDuplicateIdempotencyKey indicates a transfer already exists with the same idempotency key.
	ErrDuplicateIdempotencyKey = errors.New("duplicate idempotency key")
	// ErrTransferNotPending indicates SubmitTransfer was called on a non-pending transfer.
	ErrTransferNotPending = errors.New("transfer not pending")
	// ErrTransferNotSettleable indicates SettleTransfer cannot transition the transfer.
	ErrTransferNotSettleable = errors.New("transfer not settleable")
	// ErrAmountOrCurrencyMismatch indicates SettleTransfer amount or currency differs from the created transfer.
	ErrAmountOrCurrencyMismatch = errors.New("amount or currency mismatch")
	// ErrTransferAlreadyFinalized indicates FailTransfer was called on an already finalized transfer.
	ErrTransferAlreadyFinalized = errors.New("transfer already finalized")
	// ErrTransferNotCancellable indicates CancelTransfer was called on a non-pending transfer.
	ErrTransferNotCancellable = errors.New("transfer not cancellable")
	// ErrTransferNotFound indicates the target transfer stream does not exist.
	ErrTransferNotFound = errors.New("transfer not found")
	// ErrTransferNotPendingApproval indicates ApproveTransfer/RejectTransfer was called outside pending_approval.
	ErrTransferNotPendingApproval = errors.New("transfer not pending approval")
	// ErrSelfApprovalForbidden indicates the creator attempted to approve or reject their own transfer.
	ErrSelfApprovalForbidden = errors.New("self-approval forbidden")
	// ErrInvalidReversalRequest indicates a missing or invalid ReverseTransfer field.
	ErrInvalidReversalRequest = errors.New("invalid reversal request")
	// ErrTransferNotReversible indicates ReverseTransfer was called on a non-settled transfer.
	ErrTransferNotReversible = errors.New("transfer not reversible")
)
