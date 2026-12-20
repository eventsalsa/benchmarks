package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	lendingpublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public"
)

type sentinelError struct {
	public error
	cause  error
}

func (e sentinelError) Error() string {
	return e.public.Error()
}

func (e sentinelError) Unwrap() []error {
	return []error{e.public, e.cause}
}

func wrapSentinel(publicSentinel, cause error) error {
	return sentinelError{public: publicSentinel, cause: cause}
}

func rejectSentinel(publicSentinel, cause error) error {
	wrapped := wrapSentinel(publicSentinel, cause)
	if command.IsRejected(cause) {
		return wrapped
	}
	return command.Reject(wrapped)
}

// NewErrorClassifier maps domain refusals and persistence failures onto the canonical
// lending/public sentinels while leaving concurrency conflicts retryable by RetryMiddleware.
func NewErrorClassifier() func(error) error {
	return func(err error) error {
		if err == nil {
			return nil
		}
		if errors.Is(err, persistence.ErrNotFound) {
			return rejectSentinel(lendingpublic.ErrCopyNotFound, err)
		}
		if errors.Is(err, persistence.ErrConcurrencyConflict) {
			return wrapSentinel(lendingpublic.ErrConcurrencyConflict, err)
		}
		if publicSentinel, ok := refusalSentinel(err); ok {
			return rejectSentinel(publicSentinel, err)
		}
		return err
	}
}

func refusalSentinel(err error) (error, bool) {
	switch {
	case errors.Is(err, domain.ErrInvalidCopyMetadata), errors.Is(err, lendingpublic.ErrInvalidCopyMetadata):
		return lendingpublic.ErrInvalidCopyMetadata, true
	case errors.Is(err, domain.ErrCopyAlreadyCataloged), errors.Is(err, lendingpublic.ErrCopyAlreadyCataloged):
		return lendingpublic.ErrCopyAlreadyCataloged, true
	case errors.Is(err, domain.ErrInvalidLoanRequest), errors.Is(err, lendingpublic.ErrInvalidLoanRequest):
		return lendingpublic.ErrInvalidLoanRequest, true
	case errors.Is(err, domain.ErrCopyNotFound), errors.Is(err, lendingpublic.ErrCopyNotFound):
		return lendingpublic.ErrCopyNotFound, true
	case errors.Is(err, domain.ErrCopyNotAvailable), errors.Is(err, lendingpublic.ErrCopyNotAvailable):
		return lendingpublic.ErrCopyNotAvailable, true
	case errors.Is(err, domain.ErrInvalidReturnCondition), errors.Is(err, lendingpublic.ErrInvalidReturnCondition):
		return lendingpublic.ErrInvalidReturnCondition, true
	case errors.Is(err, domain.ErrLoanNotActive), errors.Is(err, lendingpublic.ErrLoanNotActive):
		return lendingpublic.ErrLoanNotActive, true
	case errors.Is(err, domain.ErrCopyNotPendingDisposition), errors.Is(err, lendingpublic.ErrCopyNotPendingDisposition):
		return lendingpublic.ErrCopyNotPendingDisposition, true
	case errors.Is(err, domain.ErrInvalidClearance), errors.Is(err, lendingpublic.ErrInvalidClearance):
		return lendingpublic.ErrInvalidClearance, true
	case errors.Is(err, domain.ErrCopyNotQuarantined), errors.Is(err, lendingpublic.ErrCopyNotQuarantined):
		return lendingpublic.ErrCopyNotQuarantined, true
	default:
		return nil, false
	}
}
