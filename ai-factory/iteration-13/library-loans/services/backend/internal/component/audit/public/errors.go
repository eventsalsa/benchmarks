package public

import "errors"

// Compact boundary sentinel errors for audit.
var (
	ErrInvalidInput = errors.New("audit: invalid input")
)
