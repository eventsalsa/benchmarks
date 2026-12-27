package public

import "errors"

// Compact boundary sentinel errors for lending.
var (
	ErrInvalidInput = errors.New("lending: invalid input")
	ErrNotFound     = errors.New("lending: not found")
	ErrConflict     = errors.New("lending: conflict")
	ErrIneligible   = errors.New("lending: ineligible")
)
