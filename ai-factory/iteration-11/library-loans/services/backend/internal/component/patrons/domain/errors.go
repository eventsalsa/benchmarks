package domain

import "errors"

var (
	ErrInvalidPatron    = errors.New("patrons: invalid name or email")
	ErrDuplicateEmail   = errors.New("patrons: duplicate email")
	ErrPatronNotFound   = errors.New("patrons: patron not found")
	ErrPatronErased     = errors.New("patrons: patron erased")
	ErrAlreadySuspended = errors.New("patrons: already suspended")
	ErrNotSuspended     = errors.New("patrons: not suspended")
	ErrAlreadyErased    = errors.New("patrons: already erased")
	ErrInvalidReason    = errors.New("patrons: suspension reason required")
)
