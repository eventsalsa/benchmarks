package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public"
)

// ClassifyError maps exported Payout domain sentinels to public rejection sentinels.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPayout):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidPayout, err))
	case errors.Is(err, domain.ErrPayoutNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrPayoutNotFound, err))
	case errors.Is(err, domain.ErrPayoutAlreadyTerminal):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrPayoutAlreadyTerminal, err))
	case errors.Is(err, domain.ErrInvalidWebhook):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidWebhook, err))
	case errors.Is(err, domain.ErrPayoutAlreadySettled):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrPayoutAlreadySettled, err))
	case errors.Is(err, domain.ErrPayoutNotRetryable):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrPayoutNotRetryable, err))
	case errors.Is(err, domain.ErrMaxRetryAttemptsExceeded):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrMaxRetryAttemptsExceeded, err))
	case errors.Is(err, domain.ErrInvalidFailureReason):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidFailureReason, err))
	case errors.Is(err, persistence.ErrConcurrencyConflict):
		return fmt.Errorf("%w: %w", public.ErrConflict, err)
	default:
		return nil
	}
}
