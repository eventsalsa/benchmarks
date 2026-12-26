package domain

import "errors"

var (
	ErrInvalidTransferInput    = errors.New("invalid transfer input")
	ErrTransferNotFound        = errors.New("transfer not found")
	ErrDuplicateIdempotencyKey = errors.New("duplicate idempotency key")
	ErrInvalidTransferState    = errors.New("invalid transfer state transition")
)
