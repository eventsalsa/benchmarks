package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"example.com/treasury-ledger/internal/component/ledger/domain"
	ledgerpublic "example.com/treasury-ledger/internal/component/ledger/public"
)

type mappedError struct {
	public error
	domain error
}

func (e mappedError) Error() string { return e.public.Error() }

func (e mappedError) Unwrap() []error { return []error{e.public, e.domain} }

// MapError translates ledger domain sentinels into public sentinel errors.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidTransferID):
		return mappedError{public: ledgerpublic.ErrInvalidTransferID, domain: err}
	case errors.Is(err, domain.ErrInvalidAmount):
		return mappedError{public: ledgerpublic.ErrInvalidAmount, domain: err}
	case errors.Is(err, domain.ErrInvalidCurrency):
		return mappedError{public: ledgerpublic.ErrInvalidCurrency, domain: err}
	case errors.Is(err, domain.ErrInvalidAccounts):
		return mappedError{public: ledgerpublic.ErrInvalidAccounts, domain: err}
	default:
		return err
	}
}

// ClassifyError marks expected ledger business refusals as command rejections.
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
		errors.Is(err, domain.ErrInvalidAmount) ||
		errors.Is(err, domain.ErrInvalidCurrency) ||
		errors.Is(err, domain.ErrInvalidAccounts) ||
		errors.Is(err, ledgerpublic.ErrInvalidTransferID) ||
		errors.Is(err, ledgerpublic.ErrInvalidAmount) ||
		errors.Is(err, ledgerpublic.ErrInvalidCurrency) ||
		errors.Is(err, ledgerpublic.ErrInvalidAccounts) ||
		errors.Is(err, ledgerpublic.ErrPostingNotFound)
}
