package cqrs

import (
	"errors"
	"strings"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	"github.com/clinic-queue/backend/internal/component/reception/public"
)

// ClassifyError maps reception domain errors to public sentinels and marks business rejections.
// Transient OCC conflicts are returned unwrapped so command.RetryMiddleware can retry them.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	if cqrspostgres.IsConcurrencyConflict(err) ||
		errors.Is(err, encryption.ErrKeyConflict) ||
		strings.Contains(err.Error(), "changed concurrently") {
		return err
	}
	pairs := []struct {
		dom error
		pub error
	}{
		{domain.ErrInvalidPatientDetails, public.ErrInvalidPatientDetails},
		{domain.ErrPatientAlreadyExists, public.ErrPatientAlreadyExists},
		{domain.ErrDuplicateEmail, public.ErrDuplicateEmail},
		{domain.ErrPatientNotFound, public.ErrPatientNotFound},
		{domain.ErrPatientErased, public.ErrPatientErased},
		{domain.ErrInvalidQueueEntry, public.ErrInvalidQueueEntry},
		{domain.ErrEntryAlreadyCheckedIn, public.ErrEntryAlreadyCheckedIn},
		{domain.ErrEntryNotFound, public.ErrEntryNotFound},
		{domain.ErrInvalidRoom, public.ErrInvalidRoom},
		{domain.ErrInvalidStateTransition, public.ErrInvalidStateTransition},
		{domain.ErrInvalidKioskLabel, public.ErrInvalidKioskLabel},
		{domain.ErrInvalidCredential, public.ErrInvalidCredential},
		{domain.ErrCredentialExists, public.ErrCredentialExists},
		{domain.ErrCredentialNotFound, public.ErrCredentialNotFound},
		{domain.ErrCredentialRevoked, public.ErrCredentialRevoked},
		{domain.ErrInvalidFollowUp, public.ErrInvalidFollowUp},
		{domain.ErrFollowUpExists, public.ErrFollowUpExists},
		{domain.ErrFollowUpNotFound, public.ErrFollowUpNotFound},
	}
	for _, p := range pairs {
		if errors.Is(err, p.dom) || errors.Is(err, p.pub) {
			return command.Reject(p.pub)
		}
	}
	return err
}
