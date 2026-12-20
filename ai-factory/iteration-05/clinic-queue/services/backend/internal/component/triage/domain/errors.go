package domain

import "errors"

var (
	ErrInvalidCheckIn       = errors.New("invalid check-in")
	ErrTicketAlreadyExists  = errors.New("ticket already checked in with different patient or complaint")
	ErrPatientContactErased = errors.New("patient contact already erased")
	ErrTicketNotCheckedIn   = errors.New("ticket not checked in")
	ErrAlreadyTriaged       = errors.New("ticket already triaged")
	ErrInvalidTriage        = errors.New("invalid triage")
	ErrInvalidErasure       = errors.New("invalid erasure")
)
