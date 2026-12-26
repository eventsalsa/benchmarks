package domain

import "errors"

// Domain sentinel errors for consultation aggregates.
var (
	ErrInvalidConsultation  = errors.New("consultation: invalid consultation")
	ErrConsultationExists   = errors.New("consultation: consultation already opened")
	ErrConsultationNotFound = errors.New("consultation: consultation not found")
	ErrPatientErased        = errors.New("consultation: patient erased")
	ErrAlreadyRecorded      = errors.New("consultation: consultation already recorded")
	ErrInvalidNotes         = errors.New("consultation: invalid clinical notes")
)
