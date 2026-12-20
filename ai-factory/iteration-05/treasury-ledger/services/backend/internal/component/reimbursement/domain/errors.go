package domain

import "errors"

var (
	ErrInvalidAmount          = errors.New("invalid amount")
	ErrInvalidCurrency        = errors.New("invalid currency")
	ErrPayoutNotFound         = errors.New("payout not found")
	ErrPayoutAlreadyFailed    = errors.New("payout already failed")
	ErrEmptyBankReference     = errors.New("empty bank reference")
	ErrPayoutAlreadySucceeded = errors.New("payout already succeeded")
	ErrEmptyFailureReason     = errors.New("empty failure reason")
	ErrInvalidCostCenter      = errors.New("invalid cost center")
)
