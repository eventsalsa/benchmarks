package domain

import "errors"

// Domain sentinel errors classified centrally by command.ErrorClassifierMiddleware.
var (
	ErrInvalidPatientDetails   = errors.New("invalid patient details")
	ErrEmailAlreadyRegistered  = errors.New("email already registered")
	ErrPatientNotFound         = errors.New("patient not found")
	ErrPatientDataErased       = errors.New("patient data erased")
	ErrCredentialNotFound      = errors.New("kiosk credential not found")
	ErrInvalidCredential       = errors.New("invalid or expired kiosk credential")
	ErrInvalidQueueInput       = errors.New("invalid queue input")
	ErrActiveQueueEntryExists  = errors.New("patient already has active queue entry")
	ErrQueueEntryNotFound      = errors.New("queue entry not found")
	ErrQueueEntryNotWaiting    = errors.New("queue entry is not waiting")
	ErrQueueEntryNotCalled     = errors.New("queue entry is not called")
	ErrQueueEntryNotCancelable = errors.New("queue entry cannot be cancelled")
)
