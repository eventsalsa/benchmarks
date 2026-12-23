package domain

import "errors"

// Business refusals for the ledger context.
var (
	ErrInvalidTransferID = errors.New("ledger: transfer identifier must be non-empty and consistent")
	ErrInvalidAmount     = errors.New("ledger: amount must be positive")
	ErrInvalidCurrency   = errors.New("ledger: currency must be three uppercase letters")
	ErrInvalidAccounts   = errors.New("ledger: debit and credit accounts must be non-empty and distinct")
)
