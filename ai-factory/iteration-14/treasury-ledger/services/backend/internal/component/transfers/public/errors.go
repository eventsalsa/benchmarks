package public

import "errors"

// Boundary sentinel errors exported by the transfers bounded context.
var (
	ErrInvalidRequest = errors.New("transfers: invalid request")
	ErrNotFound       = errors.New("transfers: not found")
	ErrConflict       = errors.New("transfers: conflict")
)
