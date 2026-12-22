// Package public exposes the payouts bounded context contracts and sentinel errors
// consumable by delivery adapters and other bounded contexts.
package public

import "errors"

var (
	// ErrInvalidPayout indicates invalid payout input.
	ErrInvalidPayout = errors.New("payouts: invalid payout")
	// ErrPayoutNotFound indicates no payout exists for the requested identifier.
	ErrPayoutNotFound = errors.New("payouts: payout not found")
	// ErrPayoutConflict indicates a conflicting payout payload for an existing payout.
	ErrPayoutConflict = errors.New("payouts: payout conflict")
	// ErrInvalidState indicates the payout state conflicts with the requested operation.
	ErrInvalidState = errors.New("payouts: invalid state")
	// ErrInvalidOutcome indicates a malformed bank submission outcome.
	ErrInvalidOutcome = errors.New("payouts: invalid outcome")
	// ErrInvalidWebhook indicates an unknown bank webhook status.
	ErrInvalidWebhook = errors.New("payouts: invalid webhook")
	// ErrPayoutNotRetryable indicates the payout is not in a retryable state.
	ErrPayoutNotRetryable = errors.New("payouts: payout not retryable")
	// ErrRetryLimitExceeded indicates the payout retry limit has been reached.
	ErrRetryLimitExceeded = errors.New("payouts: retry limit exceeded")
	// ErrInvalidAudit indicates invalid payout audit input.
	ErrInvalidAudit = errors.New("payouts: invalid audit")
)
