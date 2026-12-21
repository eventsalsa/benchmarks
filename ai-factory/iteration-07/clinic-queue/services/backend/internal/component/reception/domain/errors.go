package domain

import "errors"

var (
	ErrInvalidPatientDetails      = errors.New("reception: invalid patient details")
	ErrPatientAlreadyRegistered   = errors.New("reception: patient already registered")
	ErrPatientErased              = errors.New("reception: patient erased")
	ErrUnknownPatient             = errors.New("reception: unknown patient")
	ErrInvalidContactPhone        = errors.New("reception: invalid contact phone")
	ErrInvalidPriority            = errors.New("reception: invalid priority")
	ErrInvalidQueueEntry          = errors.New("reception: invalid queue entry")
	ErrQueueEntryAlreadyCheckedIn = errors.New("reception: queue entry already checked in")
	ErrUnknownQueueEntry          = errors.New("reception: unknown queue entry")
	ErrQueueEntryCancelled        = errors.New("reception: queue entry cancelled")
	ErrQueueEntryCalled           = errors.New("reception: queue entry called")
	ErrQueueEntryNoShow           = errors.New("reception: queue entry marked no-show")
	ErrInvalidRoom                = errors.New("reception: invalid room")
	ErrInvalidCancelReason        = errors.New("reception: invalid cancellation reason")
	ErrPhoneAlreadyInUse          = errors.New("reception: contact phone already in use")
)
