// Package cqrs wires patrons command/query handlers and error classification.
package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
)

// ClassifyError maps patrons domain refusals to command.Reject(public.Err*).
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPatronInput), errors.Is(err, domain.ErrInvalidContactInput):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidInput, err))
	case errors.Is(err, domain.ErrPatronNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrNotFound, err))
	case errors.Is(err, domain.ErrDuplicatePatron), errors.Is(err, domain.ErrDuplicateEmail),
		errors.Is(err, domain.ErrAlreadySuspended), errors.Is(err, domain.ErrNotSuspended),
		errors.Is(err, domain.ErrAlreadyErased):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConflict, err))
	case errors.Is(err, domain.ErrPatronErased):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrErased, err))
	default:
		return err
	}
}

// IsRetryable returns true only for transient persistence OCC conflicts.
func IsRetryable(err error) bool {
	return errors.Is(err, persistence.ErrConcurrencyConflict)
}
