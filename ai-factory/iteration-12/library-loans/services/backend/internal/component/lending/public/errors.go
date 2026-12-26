package public

import "errors"

var (
	ErrInvalidInput = errors.New("lending: invalid input")
	ErrNotFound     = errors.New("lending: not found")
	ErrConflict     = errors.New("lending: conflict")
)
