// Package public exposes the stdlib-only errors, topics, and contracts of the payouts context.
package public

import "errors"

// Public business refusals mapped to HTTP statuses by delivery adapters.
var (
	ErrInvalidPayoutID       = errors.New("invalid payout id")
	ErrInvalidExpenseID      = errors.New("invalid expense id")
	ErrInvalidEmployeeID     = errors.New("invalid employee id")
	ErrAmountMustBePositive  = errors.New("amount must be positive")
	ErrUnsupportedCurrency   = errors.New("unsupported currency")
	ErrPayoutNotFound        = errors.New("payout not found")
	ErrGatewayRefRequired    = errors.New("gateway reference required")
	ErrPayoutAlreadyFailed   = errors.New("payout already failed")
	ErrPayoutAlreadyExecuted = errors.New("payout already executed")
	ErrFailureReasonRequired = errors.New("failure reason required")
	ErrConcurrencyConflict   = errors.New("payout was modified concurrently")
)
