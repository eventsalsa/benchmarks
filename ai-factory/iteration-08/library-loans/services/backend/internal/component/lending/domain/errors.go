package domain

import "errors"

// Business refusals returned by the lending domain.
var (
	ErrCopyAlreadyExists            = errors.New("lending: copy already exists with conflicting attributes")
	ErrCopyNotFound                 = errors.New("lending: copy not found")
	ErrCopyUnavailable              = errors.New("lending: copy unavailable")
	ErrCopyNotCheckedOut            = errors.New("lending: copy is not checked out")
	ErrNotBorrower                  = errors.New("lending: return attempted by non-borrower")
	ErrInvalidISBN                  = errors.New("lending: isbn must not be empty")
	ErrInvalidTitle                 = errors.New("lending: title must not be empty")
	ErrNegativeDailyLateFee         = errors.New("lending: daily late fee must not be negative")
	ErrInvalidMaxLoanDays           = errors.New("lending: max loan days must be positive")
	ErrInvalidLateFeeAmount         = errors.New("lending: late fee amount must not be negative")
	ErrInvalidDaysLate              = errors.New("lending: days late must be positive")
	ErrReservationAlreadyActive     = errors.New("lending: patron already has an active reservation")
	ErrCopyAvailableForCheckout     = errors.New("lending: copy is available for checkout")
	ErrReservationNotFound          = errors.New("lending: reservation not found")
	ErrNotReservationOwner          = errors.New("lending: reservation belongs to another patron")
	ErrCopyReservedForAnotherPatron = errors.New("lending: copy is reserved for another patron")
)
