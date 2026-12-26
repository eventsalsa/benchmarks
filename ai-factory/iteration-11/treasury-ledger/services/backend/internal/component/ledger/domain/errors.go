package domain

import "errors"

// Domain sentinel errors for the ledger bounded context.
var (
	ErrDuplicateAccountCode = errors.New("duplicate account code")
	ErrUnsupportedCurrency  = errors.New("unsupported currency")
	ErrInvalidAccountType   = errors.New("invalid account type")
	ErrInvalidAccount       = errors.New("invalid account")
	ErrUnbalancedEntry      = errors.New("unbalanced entry")
	ErrInvalidAmount        = errors.New("invalid amount")
	ErrSameAccount          = errors.New("same debit and credit account")
)
