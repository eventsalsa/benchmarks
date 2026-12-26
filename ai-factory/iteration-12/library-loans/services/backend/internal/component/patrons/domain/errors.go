package domain

import "errors"

var (
	ErrInvalidContactDetails = errors.New("invalid contact details")
	ErrEmailAlreadyExists    = errors.New("email already registered")
	ErrPatronNotFound        = errors.New("patron not found")
	ErrPatronErased          = errors.New("patron erased")
	ErrPatronNotSuspended    = errors.New("patron not suspended")
)
