package public

import "errors"

// Compact boundary error sentinels mapped centrally in reception/infra/cqrs.
var (
	// ErrInvalidInput indicates malformed or invalid command/query input.
	ErrInvalidInput = errors.New("reception: invalid input")
	// ErrNotFound indicates a requested patient, queue entry, or credential was not found.
	ErrNotFound = errors.New("reception: not found")
	// ErrConflict indicates a state transition or uniqueness conflict.
	ErrConflict = errors.New("reception: conflict")
	// ErrUnauthorized indicates invalid or inactive kiosk credentials.
	ErrUnauthorized = errors.New("reception: unauthorized")
	// ErrForbidden indicates an authenticated actor is not allowed to perform the requested action.
	ErrForbidden = errors.New("reception: forbidden")
)
