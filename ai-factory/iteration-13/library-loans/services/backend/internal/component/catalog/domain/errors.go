// Package domain implements the pure catalog aggregates, rules, and policies.
package domain

import "errors"

// Domain sentinel errors for catalog.
var (
	ErrInvalidBookInput   = errors.New("catalog: invalid book input")
	ErrISBNAlreadyExists  = errors.New("catalog: isbn already exists")
	ErrBookNotFound       = errors.New("catalog: book not found")
	ErrInvalidCopyInput   = errors.New("catalog: invalid copy input")
	ErrBarcodeExists      = errors.New("catalog: barcode already exists")
	ErrCopyNotFound       = errors.New("catalog: copy not found")
	ErrCopyCannotCheckout = errors.New("catalog: copy cannot be checked out")
	ErrCopyRetired        = errors.New("catalog: copy is retired")
	ErrCopyAlreadyRetired = errors.New("catalog: copy already retired")
	ErrCopyNotQuarantined = errors.New("catalog: copy is not quarantined")
)
