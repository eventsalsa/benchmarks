package domain

import "errors"

// Domain sentinel errors classified centrally by command.ErrorClassifierMiddleware.
var (
	ErrInvalidConsultationInput  = errors.New("invalid consultation input")
	ErrConsultationNotFound      = errors.New("consultation not found")
	ErrConsultationNotPrepared   = errors.New("consultation not prepared")
	ErrConsultationNotInProgress = errors.New("consultation not in progress")
	ErrOutcomeRequired           = errors.New("outcome is required")
	ErrPatientDataErased         = errors.New("patient data erased")
)
