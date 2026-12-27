package public

import "errors"

var (
	// ErrInvalidRequest indicates malformed or invalid loan input.
	ErrInvalidRequest = errors.New("loans: invalid request")
	// ErrNotFound indicates the requested loan does not exist.
	ErrNotFound = errors.New("loans: not found")
	// ErrConflict indicates a loan eligibility, limit, or availability conflict.
	ErrConflict = errors.New("loans: conflict")
)
