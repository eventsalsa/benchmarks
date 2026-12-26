package public

import "errors"

// Compact boundary error sentinels exposed by the reception bounded context.
var (
	ErrInvalidInput = errors.New("reception: invalid input")
	ErrNotFound     = errors.New("reception: not found")
	ErrConflict     = errors.New("reception: conflict")
	ErrErased       = errors.New("reception: patient erased")
	ErrUnauthorized = errors.New("reception: invalid or inactive credential")
)
