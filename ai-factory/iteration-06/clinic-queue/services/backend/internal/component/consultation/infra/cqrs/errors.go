// Package cqrs implements consultation command handlers, query handlers, and
// public-contract error classification.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"clinicqueue/internal/component/consultation/domain"
	"clinicqueue/internal/component/consultation/public"
)

// MapError translates domain and encryption errors into stdlib-only public sentinels.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, encryption.ErrKeyDestroyed):
		return public.ErrEncryptionKeyDestroyed
	case errors.Is(err, domain.ErrConsultationNotFound):
		return public.ErrConsultationNotFound
	case errors.Is(err, domain.ErrMissingClinicalNotes):
		return public.ErrMissingClinicalNotes
	default:
		return err
	}
}

// ClassifyError marks expected consultation refusals via command.Reject.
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

// IsRejection reports whether err is one of consultation's declared refusals.
func IsRejection(err error) bool {
	switch {
	case errors.Is(err, public.ErrConsultationNotFound),
		errors.Is(err, public.ErrMissingClinicalNotes),
		errors.Is(err, public.ErrEncryptionKeyDestroyed):
		return true
	default:
		return false
	}
}
