// Package cqrs implements reception command handlers, query handlers, and
// public-contract error classification.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"clinicqueue/internal/component/reception/domain"
	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
)

// MapError translates domain, persistence, and encryption errors into the
// stdlib-only public sentinels consumed by delivery.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case persistence.IsContactUniqueViolation(err):
		return public.ErrDuplicatePatientContact
	case errors.Is(err, encryption.ErrKeyDestroyed):
		return public.ErrPatientKeyDestroyed
	case errors.Is(err, domain.ErrMissingPatientDetails):
		return public.ErrMissingPatientDetails
	case errors.Is(err, domain.ErrPatientAlreadyRegistered):
		return public.ErrPatientAlreadyRegistered
	case errors.Is(err, domain.ErrInvalidCheckIn):
		return public.ErrInvalidCheckIn
	case errors.Is(err, domain.ErrUnknownPatient):
		return public.ErrUnknownPatient
	case errors.Is(err, domain.ErrInvalidRoom):
		return public.ErrInvalidRoom
	case errors.Is(err, domain.ErrQueueEmpty):
		return public.ErrQueueEmpty
	case errors.Is(err, domain.ErrPatientNotFound):
		return public.ErrPatientNotFound
	case errors.Is(err, domain.ErrInvalidKioskToken):
		return public.ErrInvalidKioskToken
	case errors.Is(err, domain.ErrKioskSessionNotFound):
		return public.ErrKioskSessionNotFound
	default:
		return err
	}
}

// ClassifyError marks expected reception refusals via command.Reject so retry
// middlewares and delivery distinguish business refusals from faults.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	mapped := MapError(err)
	if IsRejection(mapped) {
		return command.Reject(mapped)
	}
	return mapped
}

// IsRejection reports whether err is one of reception's declared refusals.
func IsRejection(err error) bool {
	switch {
	case errors.Is(err, public.ErrMissingPatientDetails),
		errors.Is(err, public.ErrPatientAlreadyRegistered),
		errors.Is(err, public.ErrDuplicatePatientContact),
		errors.Is(err, public.ErrInvalidCheckIn),
		errors.Is(err, public.ErrUnknownPatient),
		errors.Is(err, public.ErrPatientErased),
		errors.Is(err, public.ErrInvalidRoom),
		errors.Is(err, public.ErrInvalidClinicID),
		errors.Is(err, public.ErrQueueEmpty),
		errors.Is(err, public.ErrPatientNotFound),
		errors.Is(err, public.ErrPatientKeyDestroyed),
		errors.Is(err, public.ErrKioskSessionNotFound),
		errors.Is(err, public.ErrInvalidKioskToken):
		return true
	default:
		return false
	}
}
