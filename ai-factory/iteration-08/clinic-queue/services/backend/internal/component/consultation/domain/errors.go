package domain

import "errors"

// Business refusals of the consultation bounded context.
var (
	ErrConsultationNotFound        = errors.New("consultation: consultation not found")
	ErrConsultationCompleted       = errors.New("consultation: consultation already completed")
	ErrPatientErased               = errors.New("consultation: patient data erased")
	ErrConsultationPatientMismatch = errors.New("consultation: consultation belongs to another patient")
)
