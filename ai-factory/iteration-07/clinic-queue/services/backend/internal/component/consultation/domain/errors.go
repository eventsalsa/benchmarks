package domain

import "errors"

var (
	ErrInvalidConsultationRequest  = errors.New("consultation: invalid consultation request")
	ErrUnknownConsultation         = errors.New("consultation: unknown consultation")
	ErrConsultationCompleted       = errors.New("consultation: consultation completed")
	ErrInvalidBillingReference     = errors.New("consultation: invalid billing reference")
	ErrInvalidClinicalNote         = errors.New("consultation: invalid clinical note")
	ErrInvalidOutcome              = errors.New("consultation: invalid outcome")
	ErrPatientErased               = errors.New("consultation: patient erased")
	ErrConsultationRedacted        = errors.New("consultation: consultation redacted")
	ErrInvalidFollowUpSchedule     = errors.New("consultation: invalid follow up schedule")
	ErrInvalidFollowUpCancellation = errors.New("consultation: invalid follow up cancellation")
	ErrUnknownFollowUp             = errors.New("consultation: unknown follow up")
	ErrFollowUpAlreadyScheduled    = errors.New("consultation: follow up already scheduled")
	ErrFollowUpCancelled           = errors.New("consultation: follow up cancelled")
)
