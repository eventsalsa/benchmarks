package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"example.com/treasury-ledger/internal/component/transfers/domain"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
)

type mappedError struct {
	public error
	domain error
}

func (e mappedError) Error() string { return e.public.Error() }

func (e mappedError) Unwrap() []error { return []error{e.public, e.domain} }

// MapError translates domain sentinels into public sentinel errors while preserving both chains.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidAmount):
		return mappedError{public: transferspublic.ErrInvalidAmount, domain: err}
	case errors.Is(err, domain.ErrInvalidCurrency):
		return mappedError{public: transferspublic.ErrInvalidCurrency, domain: err}
	case errors.Is(err, domain.ErrInvalidAccountDetails):
		return mappedError{public: transferspublic.ErrInvalidAccountDetails, domain: err}
	case errors.Is(err, domain.ErrTransferAlreadyExists):
		return mappedError{public: transferspublic.ErrTransferAlreadyExists, domain: err}
	case errors.Is(err, domain.ErrTransferNotFound):
		return mappedError{public: transferspublic.ErrTransferNotFound, domain: err}
	case errors.Is(err, domain.ErrProviderReferenceMissing):
		return mappedError{public: transferspublic.ErrProviderReferenceMissing, domain: err}
	case errors.Is(err, domain.ErrFailureCodeMissing):
		return mappedError{public: transferspublic.ErrFailureCodeMissing, domain: err}
	case errors.Is(err, domain.ErrInvalidProviderStatus):
		return mappedError{public: transferspublic.ErrInvalidProviderStatus, domain: err}
	default:
		return err
	}
}

// ClassifyError marks expected business refusals as command rejections.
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
	return errors.Is(err, transferspublic.ErrInvalidAmount) ||
		errors.Is(err, transferspublic.ErrInvalidCurrency) ||
		errors.Is(err, transferspublic.ErrInvalidAccountDetails) ||
		errors.Is(err, transferspublic.ErrTransferAlreadyExists) ||
		errors.Is(err, transferspublic.ErrTransferNotFound) ||
		errors.Is(err, transferspublic.ErrProviderReferenceMissing) ||
		errors.Is(err, transferspublic.ErrFailureCodeMissing) ||
		errors.Is(err, transferspublic.ErrInvalidProviderStatus) ||
		errors.Is(err, domain.ErrInvalidAmount) ||
		errors.Is(err, domain.ErrInvalidCurrency) ||
		errors.Is(err, domain.ErrInvalidAccountDetails) ||
		errors.Is(err, domain.ErrTransferAlreadyExists) ||
		errors.Is(err, domain.ErrTransferNotFound) ||
		errors.Is(err, domain.ErrProviderReferenceMissing) ||
		errors.Is(err, domain.ErrFailureCodeMissing) ||
		errors.Is(err, domain.ErrInvalidProviderStatus)
}
