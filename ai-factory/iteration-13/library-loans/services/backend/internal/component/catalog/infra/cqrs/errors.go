// Package cqrs wires catalog command/query handlers and error classification.
package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
)

// ClassifyError maps catalog domain refusals to command.Reject(public.Err*).
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidBookInput), errors.Is(err, domain.ErrInvalidCopyInput):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidInput, err))
	case errors.Is(err, domain.ErrBookNotFound), errors.Is(err, domain.ErrCopyNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrNotFound, err))
	case errors.Is(err, domain.ErrISBNAlreadyExists), errors.Is(err, domain.ErrBarcodeExists),
		errors.Is(err, domain.ErrCopyCannotCheckout), errors.Is(err, domain.ErrCopyRetired),
		errors.Is(err, domain.ErrCopyAlreadyRetired), errors.Is(err, domain.ErrCopyNotQuarantined):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConflict, err))
	default:
		return err
	}
}

// IsRetryable returns true only for transient persistence OCC conflicts.
func IsRetryable(err error) bool {
	return errors.Is(err, persistence.ErrConcurrencyConflict)
}
