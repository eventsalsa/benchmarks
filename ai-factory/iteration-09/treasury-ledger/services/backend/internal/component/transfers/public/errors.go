// Package public contains the published contracts and sentinel errors of transfers.
package public

import "errors"

// Public sentinel errors used by delivery adapters to map client outcomes.
var (
	ErrInvalidAmount            = errors.New("invalid amount")
	ErrInvalidCurrency          = errors.New("invalid currency")
	ErrInvalidAccountDetails    = errors.New("invalid account details")
	ErrTransferAlreadyExists    = errors.New("transfer already exists")
	ErrTransferNotFound         = errors.New("transfer not found")
	ErrProviderReferenceMissing = errors.New("provider reference missing")
	ErrFailureCodeMissing       = errors.New("failure code missing")
	ErrInvalidProviderStatus    = errors.New("invalid provider status")
)
