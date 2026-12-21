package public

import "errors"

var (
	// ErrInvalidPayout indicates invalid payout attributes.
	ErrInvalidPayout = errors.New("invalid payout")
	// ErrPayoutNotFound indicates the payout does not exist.
	ErrPayoutNotFound = errors.New("payout not found")
	// ErrPayoutAlreadyTerminal indicates the payout is already terminal.
	ErrPayoutAlreadyTerminal = errors.New("payout already terminal")
	// ErrInvalidWebhook indicates invalid webhook attributes.
	ErrInvalidWebhook = errors.New("invalid webhook")
	// ErrPayoutAlreadySettled indicates a non-duplicate webhook arrived for a settled payout.
	ErrPayoutAlreadySettled = errors.New("payout already settled")
	// ErrPayoutNotRetryable indicates the payout status cannot be retried.
	ErrPayoutNotRetryable = errors.New("payout not retryable")
	// ErrMaxRetryAttemptsExceeded indicates the payout exhausted its attempt budget.
	ErrMaxRetryAttemptsExceeded = errors.New("max retry attempts exceeded")
	// ErrInvalidFailureReason indicates FailPayout lacked a reason.
	ErrInvalidFailureReason = errors.New("invalid failure reason")
	// ErrConflict indicates a transient optimistic concurrency conflict that exhausted retries.
	ErrConflict = errors.New("concurrency conflict")
)
