package public

import "errors"

var (
	ErrInvalidRequest       = errors.New("consultation: invalid request")
	ErrConsultationNotFound = errors.New("consultation: not found")
	ErrConsultationConflict = errors.New("consultation: state conflict")
	ErrPatientNotFound      = errors.New("consultation: patient not found")
	ErrPatientErased        = errors.New("consultation: patient erased")
	ErrConsultationRedacted = errors.New("consultation: consultation redacted")
	ErrFollowUpNotFound     = errors.New("consultation: follow up not found")
	ErrFollowUpConflict     = errors.New("consultation: follow up state conflict")
	ErrConcurrencyConflict  = errors.New("consultation: concurrency conflict")
)
