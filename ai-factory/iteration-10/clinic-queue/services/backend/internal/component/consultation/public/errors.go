package public

import "errors"

// Public sentinel errors for consultation delivery mapping.
var (
	ErrInvalidConsultation  = errors.New("consultation: invalid consultation")
	ErrConsultationExists   = errors.New("consultation: consultation already opened")
	ErrConsultationNotFound = errors.New("consultation: consultation not found")
	ErrPatientErased        = errors.New("consultation: patient erased")
	ErrAlreadyRecorded      = errors.New("consultation: consultation already recorded")
	ErrInvalidNotes         = errors.New("consultation: invalid clinical notes")
)
