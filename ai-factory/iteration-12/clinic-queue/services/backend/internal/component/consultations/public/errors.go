// Package public holds versioned consultations contracts and boundary errors.
package public

import "errors"

// Compact boundary error sentinels exposed by the consultations bounded context.
var (
	ErrInvalidInput = errors.New("consultations: invalid input")
	ErrNotFound     = errors.New("consultations: not found")
	ErrConflict     = errors.New("consultations: conflict")
	ErrErased       = errors.New("consultations: patient erased")
)
