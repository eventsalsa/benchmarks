package public

import "errors"

var (
	// ErrInvalidRequest indicates malformed or invalid patron input.
	ErrInvalidRequest = errors.New("patrons: invalid request")
	// ErrNotFound indicates the requested patron does not exist.
	ErrNotFound = errors.New("patrons: not found")
	// ErrConflict indicates a patron state or uniqueness conflict.
	ErrConflict = errors.New("patrons: conflict")
)
