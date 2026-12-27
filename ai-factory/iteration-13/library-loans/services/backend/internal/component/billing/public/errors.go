package public

import "errors"

// Compact boundary sentinel errors for billing.
var (
	ErrInvalidInput = errors.New("billing: invalid input")
	ErrNotFound     = errors.New("billing: not found")
	ErrConflict     = errors.New("billing: conflict")
)
