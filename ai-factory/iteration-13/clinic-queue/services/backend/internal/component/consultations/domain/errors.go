package domain

import "errors"

// Exported business refusal sentinel errors for consultations.
var (
	ErrInvalidPatientProfile     = errors.New("invalid patient profile")
	ErrConsultationNotFound      = errors.New("consultation not found")
	ErrConsultationNotPending    = errors.New("consultation not pending")
	ErrConsultationNotInProgress = errors.New("consultation not in progress")
	ErrPatientErased             = errors.New("patient erased")
	ErrInvalidNotes              = errors.New("invalid notes")
	ErrOutcomeRequired           = errors.New("outcome required")
	ErrReferralSpecialtyRequired = errors.New("referral specialty required")
	ErrReferralDetailsNotAllowed = errors.New("referral details not allowed")
)
