package domain

import "errors"

// Business refusals for the transfers context.
var (
	ErrInvalidAmount            = errors.New("transfers: amount must be positive")
	ErrInvalidCurrency          = errors.New("transfers: currency must be three uppercase letters")
	ErrInvalidAccountDetails    = errors.New("transfers: banking details are invalid")
	ErrTransferAlreadyExists    = errors.New("transfers: transfer already exists")
	ErrTransferNotFound         = errors.New("transfers: transfer not found")
	ErrProviderReferenceMissing = errors.New("transfers: provider reference is required")
	ErrFailureCodeMissing       = errors.New("transfers: failure code is required for failed transfers")
	ErrInvalidProviderStatus    = errors.New("transfers: provider status is unsupported")
)
