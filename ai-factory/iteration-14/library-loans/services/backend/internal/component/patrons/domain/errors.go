package domain

import "errors"

var (
	// ErrInvalidPatronDetails indicates required registration details are missing or invalid.
	ErrInvalidPatronDetails = errors.New("invalid patron details")
	// ErrDuplicatePatronEmail indicates a non-erased patron already uses the normalized email.
	ErrDuplicatePatronEmail = errors.New("duplicate patron email")
	// ErrPatronNotFound indicates the patron does not exist.
	ErrPatronNotFound = errors.New("patron not found")
	// ErrPatronErased indicates the patron has been permanently erased.
	ErrPatronErased = errors.New("patron erased")
	// ErrInvalidContactDetails indicates updated contact fields are invalid.
	ErrInvalidContactDetails = errors.New("invalid contact details")
	// ErrPatronAlreadySuspended indicates the patron is already suspended.
	ErrPatronAlreadySuspended = errors.New("patron already suspended")
	// ErrPatronNotSuspended indicates reinstatement requires a suspended patron.
	ErrPatronNotSuspended = errors.New("patron not suspended")
	// ErrPatronAlreadyExists indicates a patron with the given patron_id already exists.
	ErrPatronAlreadyExists = errors.New("patron already exists")
	// ErrPatronSuspended indicates contact updates are disallowed while suspended.
	ErrPatronSuspended = errors.New("patron suspended")
	// ErrInvalidOverrideReason indicates an override reason or actor is missing or blank.
	ErrInvalidOverrideReason = errors.New("invalid override reason")
)
