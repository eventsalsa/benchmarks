package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"

	"treasury-ledger/backend/internal/component/payouts/domain"
	"treasury-ledger/backend/internal/component/payouts/public"
)

// ClassifyError maps payouts domain sentinels to public sentinels marked as command rejections.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPayout):
		return reject(public.ErrInvalidPayout, err)
	case errors.Is(err, domain.ErrPayoutNotFound):
		return reject(public.ErrPayoutNotFound, err)
	case errors.Is(err, domain.ErrPayoutConflict):
		return reject(public.ErrPayoutConflict, err)
	case errors.Is(err, domain.ErrInvalidState):
		return reject(public.ErrInvalidState, err)
	case errors.Is(err, domain.ErrInvalidOutcome):
		return reject(public.ErrInvalidOutcome, err)
	case errors.Is(err, domain.ErrInvalidWebhook):
		return reject(public.ErrInvalidWebhook, err)
	case errors.Is(err, domain.ErrPayoutNotRetryable):
		return reject(public.ErrPayoutNotRetryable, err)
	case errors.Is(err, domain.ErrRetryLimitExceeded):
		return reject(public.ErrRetryLimitExceeded, err)
	case errors.Is(err, domain.ErrInvalidAudit):
		return reject(public.ErrInvalidAudit, err)
	default:
		return nil
	}
}

func reject(publicErr error, domainErr error) error {
	return command.Reject(fmt.Errorf("%w: %w", publicErr, domainErr))
}
