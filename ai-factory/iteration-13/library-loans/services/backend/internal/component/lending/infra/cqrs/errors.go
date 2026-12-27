// Package cqrs wires lending command/query handlers and error classification.
package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	"github.com/example/library-loans/services/backend/internal/component/lending/public"
)

// ClassifyError maps lending domain refusals to command.Reject(public.Err*).
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidLoanInput), errors.Is(err, domain.ErrInvalidReturnCondition):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidInput, err))
	case errors.Is(err, domain.ErrLoanNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrNotFound, err))
	case errors.Is(err, domain.ErrPatronNotEligible), errors.Is(err, domain.ErrCopyNotAvailable):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrIneligible, err))
	case errors.Is(err, domain.ErrCopyAlreadyCheckedOut), errors.Is(err, domain.ErrLoanAlreadyReturned):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConflict, err))
	default:
		return err
	}
}

// IsRetryable returns true only for transient persistence OCC conflicts.
func IsRetryable(err error) bool {
	return errors.Is(err, persistence.ErrConcurrencyConflict)
}
