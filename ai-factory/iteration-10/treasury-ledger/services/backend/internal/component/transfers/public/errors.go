package public

import "errors"

var (
	ErrInvalidTransferInput    = errors.New("transfers: invalid transfer input")
	ErrTransferNotFound        = errors.New("transfers: transfer not found")
	ErrDuplicateIdempotencyKey = errors.New("transfers: duplicate idempotency key")
	ErrInvalidTransferState    = errors.New("transfers: invalid transfer state transition")
	ErrBankingDetailsDestroyed = errors.New("transfers: banking details key destroyed")
)
