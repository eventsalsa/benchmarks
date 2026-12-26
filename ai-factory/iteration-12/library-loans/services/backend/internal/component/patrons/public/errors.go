package public

import "errors"

var (
	ErrInvalidInput = errors.New("patrons: invalid input")
	ErrNotFound     = errors.New("patrons: not found")
	ErrConflict     = errors.New("patrons: conflict")
	ErrErased       = errors.New("patrons: erased")
)
