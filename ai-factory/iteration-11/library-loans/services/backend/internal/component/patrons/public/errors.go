package public

import "errors"

var (
	ErrInvalidInput = errors.New("patrons: invalid input")
	ErrConflict     = errors.New("patrons: conflict")
	ErrNotFound     = errors.New("patrons: not found")
	ErrErased       = errors.New("patrons: erased")
)
