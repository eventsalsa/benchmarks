package public

import "errors"

var (
	// ErrInvalidRequest indicates malformed or invalid catalog copy input.
	ErrInvalidRequest = errors.New("catalog: invalid request")
	// ErrNotFound indicates the requested copy does not exist.
	ErrNotFound = errors.New("catalog: not found")
	// ErrConflict indicates a copy lifecycle conflict.
	ErrConflict = errors.New("catalog: conflict")
)
