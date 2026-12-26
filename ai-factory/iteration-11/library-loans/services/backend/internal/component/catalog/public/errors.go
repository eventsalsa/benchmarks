package public

import "errors"

var (
	ErrInvalidInput = errors.New("catalog: invalid input")
	ErrConflict     = errors.New("catalog: conflict")
	ErrNotFound     = errors.New("catalog: not found")
)
