package public

import "errors"

// Public sentinel errors surfaced across the lending bounded context boundary.
var (
	ErrCopyNotFound                 = errors.New("lending: copy not found")
	ErrCopyAlreadyExists            = errors.New("lending: copy already exists")
	ErrCopyUnavailable              = errors.New("lending: copy unavailable")
	ErrCopyNotCheckedOut            = errors.New("lending: copy is not checked out")
	ErrNotBorrower                  = errors.New("lending: not borrower")
	ErrInvalidArgument              = errors.New("lending: invalid argument")
	ErrLateFeeNotFound              = errors.New("lending: late fee not found")
	ErrPatronErased                 = errors.New("lending: patron key destroyed")
	ErrReservationAlreadyActive     = errors.New("lending: reservation already active")
	ErrCopyAvailableForCheckout     = errors.New("lending: copy is available for checkout")
	ErrReservationNotFound          = errors.New("lending: reservation not found")
	ErrNotReservationOwner          = errors.New("lending: reservation belongs to another patron")
	ErrCopyReservedForAnotherPatron = errors.New("lending: copy is reserved for another patron")
)
