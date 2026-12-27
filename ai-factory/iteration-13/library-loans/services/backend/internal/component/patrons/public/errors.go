package public

import "errors"

// Compact boundary sentinel errors for patrons.
var (
	ErrInvalidInput = errors.New("patrons: invalid input")
	ErrNotFound     = errors.New("patrons: not found")
	ErrConflict     = errors.New("patrons: conflict")
	ErrErased       = errors.New("patrons: patron erased")
)
