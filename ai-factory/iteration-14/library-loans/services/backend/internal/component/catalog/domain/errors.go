package domain

import "errors"

var (
	// ErrInvalidCopyDetails indicates required copy fields are missing or empty.
	ErrInvalidCopyDetails = errors.New("invalid copy details")
	// ErrCopyNotFound indicates the copy does not exist.
	ErrCopyNotFound = errors.New("copy not found")
	// ErrCopyNotAvailable indicates the copy is not available for checkout.
	ErrCopyNotAvailable = errors.New("copy not available")
	// ErrCopyRetired indicates the copy has been permanently retired.
	ErrCopyRetired = errors.New("copy retired")
	// ErrCopyNotQuarantined indicates release requires a quarantined copy.
	ErrCopyNotQuarantined = errors.New("copy not quarantined")
	// ErrCopyCheckedOut indicates a checked-out copy cannot be retired.
	ErrCopyCheckedOut = errors.New("copy checked out")
	// ErrCopyAlreadyRetired indicates the copy is already retired.
	ErrCopyAlreadyRetired = errors.New("copy already retired")
	// ErrCopyAlreadyExists indicates a copy with the given copy_id already exists.
	ErrCopyAlreadyExists = errors.New("copy already exists")
)
