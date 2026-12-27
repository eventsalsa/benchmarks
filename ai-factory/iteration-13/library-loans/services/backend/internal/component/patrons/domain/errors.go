// Package domain implements the pure patrons aggregate and decision rules.
package domain

import "errors"

// Domain sentinel errors for patrons.
var (
	ErrInvalidPatronInput  = errors.New("patrons: invalid patron input")
	ErrInvalidContactInput = errors.New("patrons: invalid contact input")
	ErrDuplicatePatron     = errors.New("patrons: membership number or email already registered")
	ErrDuplicateEmail      = errors.New("patrons: email already registered")
	ErrPatronNotFound      = errors.New("patrons: patron not found")
	ErrPatronErased        = errors.New("patrons: patron is erased")
	ErrAlreadySuspended    = errors.New("patrons: patron already suspended")
	ErrNotSuspended        = errors.New("patrons: patron is not suspended")
	ErrAlreadyErased       = errors.New("patrons: patron already erased")
)
