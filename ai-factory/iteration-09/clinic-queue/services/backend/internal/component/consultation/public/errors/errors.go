package errors

import "errors"

var (
	ErrInvalidConsultationPatient  = errors.New("consultation: invalid consultation patient")
	ErrConsultationPatientErased   = errors.New("consultation: patient already erased")
	ErrConsultationPatientNotFound = errors.New("consultation: consultation patient not registered")
	ErrConsultationAlreadyExists   = errors.New("consultation: consultation already exists")
	ErrInvalidConsultation         = errors.New("consultation: invalid consultation")
	ErrConsultationNotFound        = errors.New("consultation: consultation not found")
	ErrFollowUpAlreadyExists       = errors.New("consultation: follow-up already exists")
	ErrInvalidFollowUp             = errors.New("consultation: invalid follow-up")
	ErrFollowUpNotFound            = errors.New("consultation: follow-up not found")
)
