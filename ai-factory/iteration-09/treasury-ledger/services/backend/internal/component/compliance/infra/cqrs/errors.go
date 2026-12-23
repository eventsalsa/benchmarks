package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"example.com/treasury-ledger/internal/component/compliance/domain"
	compliancepublic "example.com/treasury-ledger/internal/component/compliance/public"
)

type mappedError struct {
	public error
	domain error
}

func (e mappedError) Error() string { return e.public.Error() }

func (e mappedError) Unwrap() []error { return []error{e.public, e.domain} }

// MapError translates compliance domain sentinels into public sentinel errors.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidTransferID):
		return mappedError{public: compliancepublic.ErrInvalidTransferID, domain: err}
	case errors.Is(err, domain.ErrInvalidDecision):
		return mappedError{public: compliancepublic.ErrInvalidDecision, domain: err}
	case errors.Is(err, domain.ErrReasonMissing):
		return mappedError{public: compliancepublic.ErrReasonMissing, domain: err}
	case errors.Is(err, domain.ErrReasonTooLong):
		return mappedError{public: compliancepublic.ErrReasonTooLong, domain: err}
	case errors.Is(err, domain.ErrReviewNotFound):
		return mappedError{public: compliancepublic.ErrReviewNotFound, domain: err}
	case errors.Is(err, domain.ErrReviewConflict):
		return mappedError{public: compliancepublic.ErrReviewConflict, domain: err}
	default:
		return err
	}
}

// ClassifyError marks expected compliance business refusals as command rejections.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	if isBusinessRejection(err) {
		return command.Reject(err)
	}
	return err
}

// IsRetryable reports transient concurrency faults eligible for retry.
func IsRetryable(err error) bool {
	if err == nil || command.IsRejected(err) || isBusinessRejection(err) {
		return false
	}
	return cqrspostgres.IsConcurrencyConflict(err)
}

func isBusinessRejection(err error) bool {
	return errors.Is(err, domain.ErrInvalidTransferID) ||
		errors.Is(err, domain.ErrInvalidCustomerID) ||
		errors.Is(err, domain.ErrInvalidAmount) ||
		errors.Is(err, domain.ErrInvalidCurrency) ||
		errors.Is(err, domain.ErrInvalidThreshold) ||
		errors.Is(err, domain.ErrNotHighValue) ||
		errors.Is(err, domain.ErrReviewNotFound) ||
		errors.Is(err, domain.ErrInvalidDecision) ||
		errors.Is(err, domain.ErrReasonMissing) ||
		errors.Is(err, domain.ErrReasonTooLong) ||
		errors.Is(err, domain.ErrReviewerMissing) ||
		errors.Is(err, domain.ErrReviewConflict) ||
		errors.Is(err, compliancepublic.ErrInvalidTransferID) ||
		errors.Is(err, compliancepublic.ErrInvalidDecision) ||
		errors.Is(err, compliancepublic.ErrReasonMissing) ||
		errors.Is(err, compliancepublic.ErrReasonTooLong) ||
		errors.Is(err, compliancepublic.ErrReviewNotFound) ||
		errors.Is(err, compliancepublic.ErrReviewConflict)
}
