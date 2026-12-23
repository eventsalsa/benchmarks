package domain

import "errors"

var (
	ErrPatientAlreadyExists         = errors.New("reception: patient already exists")
	ErrInvalidPatientProfile        = errors.New("reception: invalid patient profile")
	ErrDuplicatePatientEmail        = errors.New("reception: email already registered")
	ErrInvalidEraseTimestamp        = errors.New("reception: erase timestamp must be non-zero")
	ErrPatientNotFound              = errors.New("reception: patient not found")
	ErrQueueEntryAlreadyExists      = errors.New("reception: queue entry already exists")
	ErrInvalidQueueEntry            = errors.New("reception: invalid queue entry")
	ErrPatientUnavailable           = errors.New("reception: patient not registered or erased")
	ErrDuplicateActiveTicket        = errors.New("reception: ticket number already active")
	ErrQueueEntryNotFound           = errors.New("reception: queue entry not found")
	ErrQueueEntryNotWaiting         = errors.New("reception: queue entry not waiting")
	ErrInvalidQueuePriority         = errors.New("reception: invalid queue priority")
	ErrQueueEntryTerminal           = errors.New("reception: queue entry already terminal")
	ErrQueueEntryNotCalled          = errors.New("reception: queue entry not called")
	ErrKioskCredentialAlreadyExists = errors.New("reception: kiosk credential already exists")
	ErrInvalidKioskCredential       = errors.New("reception: invalid kiosk credential")
	ErrKioskCredentialNotFound      = errors.New("reception: kiosk credential not found")
)
