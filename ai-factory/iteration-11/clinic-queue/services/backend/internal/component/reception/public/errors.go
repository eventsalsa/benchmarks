// Package public exposes versioned reception contracts, topics, and boundary sentinel errors.
//
//go:generate go tool buf generate ../../../../../contracts/protos
package public

import "errors"

// Compact coarse boundary sentinels mapped from internal domain errors in reception/infra/cqrs.
var (
	ErrInvalidInput       = errors.New("reception: invalid input")
	ErrEmailAlreadyExists = errors.New("reception: email already registered")
	ErrPatientNotFound    = errors.New("reception: patient not found")
	ErrPatientErased      = errors.New("reception: patient data erased")
	ErrCredentialNotFound = errors.New("reception: kiosk credential not found")
	ErrCredentialInvalid  = errors.New("reception: invalid or expired kiosk credential")
	ErrQueueEntryNotFound = errors.New("reception: queue entry not found")
	ErrActiveQueueEntry   = errors.New("reception: patient already has active queue entry")
	ErrInvalidQueueState  = errors.New("reception: invalid queue entry state transition")
)
