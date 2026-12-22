package domain

import "errors"

var (
	// ErrInvalidPayout indicates a payout command with missing or inconsistent fields.
	ErrInvalidPayout = errors.New("payouts: invalid payout")
	// ErrPayoutNotFound indicates no payout exists for the requested identifier.
	ErrPayoutNotFound = errors.New("payouts: payout not found")
	// ErrPayoutConflict indicates a re-queue with a payload differing from the existing payout.
	ErrPayoutConflict = errors.New("payouts: payout conflict")
	// ErrInvalidState indicates a command or callback conflicts with the current payout state.
	ErrInvalidState = errors.New("payouts: invalid state")
	// ErrInvalidOutcome indicates a malformed bank submission outcome.
	ErrInvalidOutcome = errors.New("payouts: invalid outcome")
	// ErrInvalidWebhook indicates an unknown bank webhook status.
	ErrInvalidWebhook = errors.New("payouts: invalid webhook")
	// ErrPayoutNotRetryable indicates a retry requested for a payout that is not failed or retrying.
	ErrPayoutNotRetryable = errors.New("payouts: payout not retryable")
	// ErrRetryLimitExceeded indicates the payout reached the maximum of 3 prior retries.
	ErrRetryLimitExceeded = errors.New("payouts: retry limit exceeded")
	// ErrInvalidAudit indicates a malformed payout audit command.
	ErrInvalidAudit = errors.New("payouts: invalid audit")
)
