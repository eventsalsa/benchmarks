package public

import "errors"

var (
	// ErrInvalidRequest indicates malformed or invalid fine input.
	ErrInvalidRequest = errors.New("fines: invalid request")
	// ErrNotFound indicates the requested fine does not exist.
	ErrNotFound = errors.New("fines: not found")
	// ErrConflict indicates a fine lifecycle conflict.
	ErrConflict = errors.New("fines: conflict")
)
