package domain

import "errors"

// Domain sentinel errors for the ledger bounded context.
var (
	ErrInvalidAccount   = errors.New("ledger: invalid account request")
	ErrAccountExists    = errors.New("ledger: account already exists")
	ErrAccountNotFound  = errors.New("ledger: account not found")
	ErrInvalidEntry     = errors.New("ledger: invalid journal entry")
	ErrCurrencyMismatch = errors.New("ledger: currency mismatch")
)
