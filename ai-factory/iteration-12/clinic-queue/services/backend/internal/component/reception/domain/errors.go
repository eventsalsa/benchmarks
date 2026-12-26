// Package domain holds the pure reception bounded-context model, invariants, and policies.
package domain

import "errors"

// Exported domain sentinel errors for the reception bounded context.
var (
	ErrInvalidPatientDetails = errors.New("invalid patient details")
	ErrDuplicateEmail        = errors.New("duplicate email")
	ErrPatientAlreadyErased  = errors.New("patient already erased")
	ErrPatientNotFound       = errors.New("patient not found")
	ErrPatientErased         = errors.New("patient erased")
	ErrPatientAlreadyActive  = errors.New("patient already active in queue")
	ErrQueueEmpty            = errors.New("queue empty")
	ErrInvalidQueueDate      = errors.New("invalid queue date")
	ErrInvalidPriority       = errors.New("invalid priority")
	ErrTicketNotFound        = errors.New("ticket not found")
	ErrTicketNotCancellable  = errors.New("ticket not cancellable")
	ErrTicketNotCalled       = errors.New("ticket not called")
	ErrInvalidReason         = errors.New("invalid reason")
	ErrInvalidExpiry         = errors.New("invalid expiry")
	ErrCredentialNotFound    = errors.New("credential not found")
	ErrCredentialInvalid     = errors.New("credential invalid")
	ErrCredentialExpired     = errors.New("credential expired")
	ErrCredentialRevoked     = errors.New("credential revoked")
)
