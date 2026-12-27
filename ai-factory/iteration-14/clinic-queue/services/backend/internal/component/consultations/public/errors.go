package public

import "errors"

// Compact boundary error sentinels mapped centrally in consultations/infra/cqrs.
var (
	// ErrInvalidInput indicates malformed or invalid command/query input.
	ErrInvalidInput = errors.New("consultations: invalid input")
	// ErrNotFound indicates a requested consultation was not found.
	ErrNotFound = errors.New("consultations: not found")
	// ErrConflict indicates an invalid consultation state transition or missing prerequisite.
	ErrConflict = errors.New("consultations: conflict")
	// ErrPersonalDataErased indicates personal data writes are prohibited after erasure.
	ErrPersonalDataErased = errors.New("consultations: personal data erased")
)
