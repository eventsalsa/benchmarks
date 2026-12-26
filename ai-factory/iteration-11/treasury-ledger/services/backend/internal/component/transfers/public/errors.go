package public

import "errors"

// Public boundary sentinel errors for the transfers bounded context.
var (
	ErrInvalidAmount          = errors.New("invalid transfer amount")
	ErrSameAccount            = errors.New("source and destination accounts must differ")
	ErrUnsupportedCurrency    = errors.New("unsupported currency")
	ErrCurrencyMismatch       = errors.New("transfer currency does not match account currency")
	ErrInvalidBankingDetails  = errors.New("invalid banking details")
	ErrInvalidTransferID      = errors.New("invalid transfer id")
	ErrTransferNotFound       = errors.New("transfer not found")
	ErrTransferAlreadyFailed  = errors.New("transfer already failed")
	ErrInvalidCallbackOutcome = errors.New("invalid settlement callback outcome")
)
