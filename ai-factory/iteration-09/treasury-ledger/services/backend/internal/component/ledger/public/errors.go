// Package public contains the published contracts and sentinel errors of ledger.
package public

import "errors"

// Public sentinel errors used by delivery adapters.
var (
	ErrInvalidTransferID = errors.New("invalid transfer id")
	ErrInvalidAmount     = errors.New("invalid amount")
	ErrInvalidCurrency   = errors.New("invalid currency")
	ErrInvalidAccounts   = errors.New("invalid accounts")
	ErrPostingNotFound   = errors.New("posting not found")
)
