package public

import "errors"

// Coarse public boundary sentinel errors for the ledger bounded context.
var (
	ErrInvalidAccount = errors.New("ledger: invalid account request")
	ErrInvalidEntry   = errors.New("ledger: invalid journal entry")
	ErrNotFound       = errors.New("ledger: resource not found")
	ErrConflict       = errors.New("ledger: conflict")
)
