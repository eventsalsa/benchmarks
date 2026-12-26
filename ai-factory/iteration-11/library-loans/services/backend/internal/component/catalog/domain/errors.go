package domain

import "errors"

var (
	ErrInvalidBook        = errors.New("catalog: invalid book metadata")
	ErrDuplicateISBN      = errors.New("catalog: duplicate isbn")
	ErrBookNotFound       = errors.New("catalog: book not found")
	ErrDuplicateBarcode   = errors.New("catalog: duplicate barcode")
	ErrInvalidBarcode     = errors.New("catalog: barcode required")
	ErrCopyNotFound       = errors.New("catalog: copy not found")
	ErrCopyNotAvailable   = errors.New("catalog: copy not available")
	ErrCopyNotQuarantined = errors.New("catalog: copy not quarantined")
	ErrCopyCheckedOut     = errors.New("catalog: copy checked out")
	ErrCopyRetired        = errors.New("catalog: copy retired")
)
