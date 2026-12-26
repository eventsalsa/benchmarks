package public

import "errors"

// Public boundary sentinel errors for the ledger bounded context.
var (
	ErrDuplicateAccountCode = errors.New("duplicate account code")
	ErrUnsupportedCurrency  = errors.New("unsupported currency")
	ErrInvalidAccountType   = errors.New("invalid account type")
	ErrInvalidAccount       = errors.New("invalid account details")
	ErrAccountNotFound      = errors.New("account not found")
	ErrUnbalancedEntry      = errors.New("unbalanced journal entry")
	ErrInvalidAmount        = errors.New("invalid entry amount")
	ErrSameAccount          = errors.New("debit and credit accounts must differ")
)
