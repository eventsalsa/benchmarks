package domain

import "errors"

var (
	// ErrInvalidPayout indicates invalid payout attributes or a conflicting idempotent replay.
	ErrInvalidPayout = errors.New("invalid payout")
	// ErrPayoutNotFound indicates no payout exists for the requested id.
	ErrPayoutNotFound = errors.New("payout not found")
	// ErrPayoutAlreadyTerminal indicates the payout is already settled or failed with a different reason.
	ErrPayoutAlreadyTerminal = errors.New("payout already terminal")
	// ErrInvalidWebhook indicates invalid webhook payload attributes.
	ErrInvalidWebhook = errors.New("invalid webhook")
	// ErrPayoutAlreadySettled indicates a non-duplicate webhook arrived for a settled payout.
	ErrPayoutAlreadySettled = errors.New("payout already settled")
	// ErrPayoutNotRetryable indicates the payout status does not allow retry.
	ErrPayoutNotRetryable = errors.New("payout not retryable")
	// ErrMaxRetryAttemptsExceeded indicates the payout reached the attempt cap.
	ErrMaxRetryAttemptsExceeded = errors.New("max retry attempts exceeded")
	// ErrInvalidFailureReason indicates FailPayout was called without a reason.
	ErrInvalidFailureReason = errors.New("invalid failure reason")
)
