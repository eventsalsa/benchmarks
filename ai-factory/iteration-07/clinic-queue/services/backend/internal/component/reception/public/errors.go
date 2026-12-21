package public

import "errors"

var (
	ErrInvalidRequest           = errors.New("reception: invalid request")
	ErrPatientValidation        = errors.New("reception: invalid patient details")
	ErrPatientNotFound          = errors.New("reception: patient not found")
	ErrPatientAlreadyRegistered = errors.New("reception: patient already registered")
	ErrPhoneAlreadyInUse        = errors.New("reception: contact phone already in use")
	ErrPatientErased            = errors.New("reception: patient erased")
	ErrQueueEntryValidation     = errors.New("reception: invalid queue entry")
	ErrQueueEntryNotFound       = errors.New("reception: queue entry not found")
	ErrQueueEntryConflict       = errors.New("reception: queue entry state conflict")
	ErrKioskTokenValidation     = errors.New("reception: invalid kiosk token request")
	ErrKioskTokenNotFound       = errors.New("reception: kiosk token not found")
	ErrKioskTokenExists         = errors.New("reception: kiosk token already exists")
	ErrConcurrencyConflict      = errors.New("reception: concurrency conflict")
)
