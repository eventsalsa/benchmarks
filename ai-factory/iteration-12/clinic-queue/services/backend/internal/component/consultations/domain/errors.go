// Package domain holds the pure consultations bounded-context model, invariants, and policies.
package domain

import "errors"

// Exported domain sentinel errors for the consultations bounded context.
var (
	ErrTicketNotCalled            = errors.New("ticket not called")
	ErrConsultationAlreadyStarted = errors.New("consultation already started")
	ErrConsultationNotFound       = errors.New("consultation not found")
	ErrConsultationNotActive      = errors.New("consultation not active")
	ErrPatientErased              = errors.New("patient erased")
	ErrEmptyNotes                 = errors.New("empty notes")
	ErrInvalidOutcome             = errors.New("invalid outcome")
	ErrOutcomeNotRecorded         = errors.New("outcome not recorded")
	ErrInvalidConsultationDetails = errors.New("invalid consultation details")
)
