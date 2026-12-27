// Package domain contains pure aggregates, commands, sentinel errors, policies,
// and deciders for the consultations bounded context.
package domain

import "errors"

// Business refusal sentinels matching specs/consultations/consultations.choreo and domain.md.
var (
	// ErrConsultationNotAwaitingStart indicates StartConsultation targeted a non-awaiting consultation.
	ErrConsultationNotAwaitingStart = errors.New("consultation not awaiting start")
	// ErrConsultationNotInProgress indicates an action requires an in-progress consultation.
	ErrConsultationNotInProgress = errors.New("consultation not in progress")
	// ErrPatientPersonalDataErased indicates personal data writes are prohibited after erasure.
	ErrPatientPersonalDataErased = errors.New("patient personal data erased")
	// ErrInvalidOutcomeCode indicates an unsupported consultation outcome code.
	ErrInvalidOutcomeCode = errors.New("invalid outcome code")
	// ErrOutcomeRequiredBeforeCompletion indicates CompleteConsultation was called without an outcome.
	ErrOutcomeRequiredBeforeCompletion = errors.New("outcome required before completion")
	// ErrInvalidReferralDetails indicates missing/invalid referral_specialty or referral fields on non-referred outcome.
	ErrInvalidReferralDetails = errors.New("invalid referral details")
	// ErrInvalidConsultationInput indicates malformed command input such as empty note text.
	ErrInvalidConsultationInput = errors.New("invalid consultation input")
)
