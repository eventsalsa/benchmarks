package public

import "errors"

var (
	// ErrInvalidRequest indicates malformed or invalid audit query input.
	ErrInvalidRequest = errors.New("audit: invalid request")
)
