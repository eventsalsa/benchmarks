package public

import "errors"

var (
	ErrInvalidInput = errors.New("loans: invalid input")
	ErrConflict     = errors.New("loans: conflict")
	ErrNotFound     = errors.New("loans: not found")
)
