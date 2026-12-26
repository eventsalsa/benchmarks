package public

import "errors"

var (
	ErrInvalidInput = errors.New("fines: invalid input")
	ErrNotFound     = errors.New("fines: not found")
	ErrConflict     = errors.New("fines: conflict")
)
