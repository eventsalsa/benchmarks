package public

import "errors"

// Boundary sentinel errors exported by the ledger bounded context.
var (
	ErrInvalidRequest = errors.New("ledger: invalid request")
	ErrNotFound       = errors.New("ledger: not found")
	ErrConflict       = errors.New("ledger: conflict")
)
