package domain

import "errors"

// Exported business refusal sentinel errors for reception.
var (
	ErrInvalidPatientDetails     = errors.New("invalid patient details")
	ErrDuplicatePatientEmail     = errors.New("duplicate patient email")
	ErrPatientNotFound           = errors.New("patient not found")
	ErrPatientNotActive          = errors.New("patient not active")
	ErrInvalidCheckInRequest     = errors.New("invalid check-in request")
	ErrKioskPriorityNotAllowed   = errors.New("kiosk priority not allowed")
	ErrPatientAlreadyCheckedIn   = errors.New("patient already checked in")
	ErrInvalidRoomCode           = errors.New("invalid room code")
	ErrNoWaitingPatients         = errors.New("no waiting patients")
	ErrEntryNotFound             = errors.New("entry not found")
	ErrEntryNotWaiting           = errors.New("entry not waiting")
	ErrInvalidPriorityEscalation = errors.New("invalid priority escalation")
	ErrInvalidEscalationReason   = errors.New("invalid escalation reason")
	ErrEntryCannotBeCancelled    = errors.New("entry cannot be cancelled")
	ErrEntryNotCalled            = errors.New("entry not called")
	ErrInvalidCredentialRequest  = errors.New("invalid credential request")
	ErrCredentialNotFound        = errors.New("credential not found")
	ErrCredentialRevoked         = errors.New("credential revoked")
	ErrCredentialExpired         = errors.New("credential expired")
)
