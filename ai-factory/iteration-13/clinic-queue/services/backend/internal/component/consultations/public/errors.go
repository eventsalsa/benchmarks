package public

import "errors"

// Compact boundary sentinel errors exposed by consultations.
var (
	ErrInvalidInput = errors.New("consultations: invalid input")
	ErrNotFound     = errors.New("consultations: not found")
	ErrConflict     = errors.New("consultations: conflict")
	ErrErased       = errors.New("consultations: patient erased")
)
