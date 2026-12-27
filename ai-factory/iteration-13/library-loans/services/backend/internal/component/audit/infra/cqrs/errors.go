// Package cqrs wires audit command/query handlers and error classification.
package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	"github.com/example/library-loans/services/backend/internal/component/audit/public"
)

// ClassifyError maps audit domain refusals to command.Reject(public.Err*).
func ClassifyError(err error) error {
	if errors.Is(err, domain.ErrInvalidAuditInput) {
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidInput, err))
	}
	return err
}

// IsRetryable returns true only for transient persistence OCC conflicts.
func IsRetryable(err error) bool {
	return errors.Is(err, persistence.ErrConcurrencyConflict)
}
