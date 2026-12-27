package domain

import "errors"

// Exported business refusal sentinel errors for the transfers bounded context.
var (
	ErrInvalidTransferRequest   = errors.New("invalid transfer request")
	ErrDuplicateIdempotencyKey  = errors.New("duplicate idempotency key")
	ErrTransferNotFound         = errors.New("transfer not found")
	ErrSettlementStateConflict  = errors.New("settlement state conflict")
	ErrSettlementMismatch       = errors.New("settlement amount or currency mismatch")
	ErrTransferAlreadyFinalized = errors.New("transfer already finalized")
	ErrTransferNotSettled       = errors.New("transfer not settled")
	ErrPostingMismatch          = errors.New("posting mismatch")
)
