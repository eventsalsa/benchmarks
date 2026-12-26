package domain

import "errors"

var (
	ErrInvalidOverdueDays = errors.New("invalid overdue days")
	ErrFineNotFound       = errors.New("fine not found")
	ErrFineAlreadyPaid    = errors.New("fine already paid")
)
