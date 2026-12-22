// Package public exposes the consultation context's published commands, queries, and errors.
package public

import "errors"

// Published business refusals of the consultation bounded context.
var (
	ErrConsultationNotFound        = errors.New("consultation: consultation not found")
	ErrConsultationCompleted       = errors.New("consultation: consultation already completed")
	ErrPatientErased               = errors.New("consultation: patient data erased")
	ErrConsultationPatientMismatch = errors.New("consultation: consultation belongs to another patient")
	ErrPatientNotFound             = errors.New("consultation: patient not found")
	ErrFollowUpNotFound            = errors.New("consultation: follow-up not found")
)
