package domain

import "errors"

var (
	// ErrInvalidLateFee indicates overdue days or amount are invalid.
	ErrInvalidLateFee = errors.New("invalid late fee")
	// ErrFineNotFound indicates the fine does not exist.
	ErrFineNotFound = errors.New("fine not found")
	// ErrFineNotOpen indicates the fine is already paid or waived.
	ErrFineNotOpen = errors.New("fine not open")
)
