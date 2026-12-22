// Package public exposes the reception context's published commands, queries, errors, and events.
package public

import "errors"

// Published business refusals of the reception bounded context.
var (
	ErrPatientNotFound           = errors.New("reception: patient not found")
	ErrPatientErased             = errors.New("reception: patient data erased")
	ErrQueueEntryNotFound        = errors.New("reception: queue entry not found")
	ErrQueueEntryNotActive       = errors.New("reception: queue entry is not active")
	ErrQueueEntryPatientMismatch = errors.New("reception: queue entry belongs to another patient")
	ErrKioskTokenNotFound        = errors.New("reception: kiosk token not found")
	ErrKioskTokenNotActive       = errors.New("reception: kiosk token is not active")
)
