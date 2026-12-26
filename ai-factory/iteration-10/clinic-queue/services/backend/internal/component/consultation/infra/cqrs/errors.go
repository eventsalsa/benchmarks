package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/clinic-queue/backend/internal/component/consultation/domain"
	"github.com/clinic-queue/backend/internal/component/consultation/public"
)

// ClassifyError maps consultation domain errors to public sentinels and marks business rejections.
// Transient OCC conflicts are returned unwrapped so command.RetryMiddleware can retry them.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	if cqrspostgres.IsConcurrencyConflict(err) {
		return err
	}
	pairs := []struct {
		dom error
		pub error
	}{
		{domain.ErrInvalidConsultation, public.ErrInvalidConsultation},
		{domain.ErrConsultationExists, public.ErrConsultationExists},
		{domain.ErrConsultationNotFound, public.ErrConsultationNotFound},
		{domain.ErrPatientErased, public.ErrPatientErased},
		{domain.ErrAlreadyRecorded, public.ErrAlreadyRecorded},
		{domain.ErrInvalidNotes, public.ErrInvalidNotes},
	}
	for _, p := range pairs {
		if errors.Is(err, p.dom) || errors.Is(err, p.pub) {
			return command.Reject(p.pub)
		}
	}
	return err
}
