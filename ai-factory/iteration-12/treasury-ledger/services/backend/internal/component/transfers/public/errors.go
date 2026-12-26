package public

import "errors"

// Coarse public boundary sentinel errors for the transfers bounded context.
var (
	ErrInvalidTransfer = errors.New("transfers: invalid transfer request")
	ErrNotFound        = errors.New("transfers: transfer not found")
	ErrConflict        = errors.New("transfers: transfer state conflict")
)
