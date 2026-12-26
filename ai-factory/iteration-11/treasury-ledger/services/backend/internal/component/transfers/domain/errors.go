package domain

import "errors"

// Domain sentinel errors for the transfers bounded context.
var (
	ErrInvalidAmount          = errors.New("invalid amount")
	ErrSameAccount            = errors.New("same source and destination account")
	ErrUnsupportedCurrency    = errors.New("unsupported currency")
	ErrCurrencyMismatch       = errors.New("transfer currency mismatch")
	ErrInvalidBankingDetails  = errors.New("invalid banking details")
	ErrInvalidTransferID      = errors.New("invalid transfer id")
	ErrTransferNotFound       = errors.New("transfer not found")
	ErrTransferAlreadyFailed  = errors.New("transfer already failed")
	ErrInvalidCallbackOutcome = errors.New("invalid callback outcome")
)
