package domain

import "errors"

var (
	ErrInvalidPayoutID      = errors.New("invalid payout id")
	ErrInvalidExpenseID     = errors.New("invalid expense id")
	ErrInvalidEmployeeID    = errors.New("invalid employee id")
	ErrAmountMustBePositive = errors.New("amount must be positive")
	ErrUnsupportedCurrency  = errors.New("unsupported currency")

	ErrPayoutNotFound        = errors.New("payout not found")
	ErrPayoutAlreadyFailed   = errors.New("payout already failed")
	ErrGatewayRefRequired    = errors.New("gateway reference required")
	ErrPayoutAlreadyExecuted = errors.New("payout already executed")
	ErrFailureReasonRequired = errors.New("failure reason required")
)
