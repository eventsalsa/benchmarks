// Package cqrs wires billing command/query handlers and error classification.
package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/billing/domain"
	"github.com/example/library-loans/services/backend/internal/component/billing/public"
)

// ClassifyError maps billing domain refusals to command.Reject(public.Err*).
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidFineInput), errors.Is(err, domain.ErrInvalidWaiverReason):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidInput, err))
	case errors.Is(err, domain.ErrFineNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrNotFound, err))
	case errors.Is(err, domain.ErrFineNotUnpaid):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConflict, err))
	default:
		return err
	}
}

// IsRetryable returns true only for transient persistence OCC conflicts.
func IsRetryable(err error) bool {
	return errors.Is(err, persistence.ErrConcurrencyConflict)
}
