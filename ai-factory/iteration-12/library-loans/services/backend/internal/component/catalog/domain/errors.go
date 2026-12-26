package domain

import "errors"

var (
	ErrInvalidBookMetadata = errors.New("invalid book metadata")
	ErrISBNAlreadyExists   = errors.New("isbn already exists")
	ErrBookNotFound        = errors.New("book not found")
	ErrBarcodeAlreadyExist = errors.New("barcode already exists")
	ErrCopyNotFound        = errors.New("copy not found")
	ErrCopyUnavailable     = errors.New("copy unavailable")
	ErrCopyNotQuarantined  = errors.New("copy not quarantined")
	ErrCopyCheckedOut      = errors.New("copy checked out")
)
