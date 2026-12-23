package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	publicerrors "clinicqueue.dev/backend/internal/component/consultation/public/errors"
)

func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidConsultationPatient):
		return command.Reject(publicerrors.ErrInvalidConsultationPatient)
	case errors.Is(err, domain.ErrConsultationPatientErased):
		return command.Reject(publicerrors.ErrConsultationPatientErased)
	case errors.Is(err, domain.ErrConsultationPatientNotFound):
		return command.Reject(publicerrors.ErrConsultationPatientNotFound)
	case errors.Is(err, domain.ErrConsultationAlreadyExists):
		return command.Reject(publicerrors.ErrConsultationAlreadyExists)
	case errors.Is(err, domain.ErrInvalidConsultation):
		return command.Reject(publicerrors.ErrInvalidConsultation)
	case errors.Is(err, domain.ErrFollowUpAlreadyExists):
		return command.Reject(publicerrors.ErrFollowUpAlreadyExists)
	case errors.Is(err, domain.ErrInvalidFollowUp):
		return command.Reject(publicerrors.ErrInvalidFollowUp)
	case errors.Is(err, encryption.ErrKeyDestroyed), errors.Is(err, encryption.ErrKeyNotFound):
		return command.Reject(publicerrors.ErrConsultationPatientErased)
	default:
		return err
	}
}
