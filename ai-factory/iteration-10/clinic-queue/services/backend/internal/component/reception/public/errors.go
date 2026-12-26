package public

import "errors"

// Public sentinel errors for reception delivery mapping.
var (
	ErrInvalidPatientDetails  = errors.New("reception: invalid patient details")
	ErrPatientAlreadyExists   = errors.New("reception: patient already registered")
	ErrDuplicateEmail         = errors.New("reception: duplicate email")
	ErrPatientNotFound        = errors.New("reception: patient not found")
	ErrPatientErased          = errors.New("reception: patient erased")
	ErrInvalidQueueEntry      = errors.New("reception: invalid queue entry")
	ErrEntryAlreadyCheckedIn  = errors.New("reception: queue entry already checked in")
	ErrEntryNotFound          = errors.New("reception: queue entry not found")
	ErrInvalidRoom            = errors.New("reception: invalid room")
	ErrInvalidStateTransition = errors.New("reception: invalid queue state transition")
	ErrInvalidKioskLabel      = errors.New("reception: invalid kiosk label")
	ErrInvalidCredential      = errors.New("reception: invalid kiosk credential")
	ErrCredentialExists       = errors.New("reception: kiosk credential already issued")
	ErrCredentialNotFound     = errors.New("reception: kiosk credential not found")
	ErrCredentialRevoked      = errors.New("reception: kiosk credential revoked")
	ErrInvalidFollowUp        = errors.New("reception: invalid follow-up")
	ErrFollowUpExists         = errors.New("reception: follow-up already scheduled")
	ErrFollowUpNotFound       = errors.New("reception: follow-up not found")
)
