package public

import "errors"

// Compact boundary sentinel errors exposed by reception.
var (
	ErrInvalidInput = errors.New("reception: invalid input")
	ErrNotFound     = errors.New("reception: not found")
	ErrConflict     = errors.New("reception: conflict")
	ErrUnauthorized = errors.New("reception: unauthorized")
	ErrInactive     = errors.New("reception: inactive subject")
)
