package public

import "errors"

var (
	ErrInvalidInput = errors.New("fines: invalid input")
	ErrConflict     = errors.New("fines: conflict")
	ErrNotFound     = errors.New("fines: not found")
)
