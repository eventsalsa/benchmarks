package domain

import "errors"

// Exported business refusal sentinels. Each maps 1:1 to a refusal in
// specs/lending/domain.md and is classified centrally on the command bus.
var (
	ErrInvalidCopyID         = errors.New("invalid copy identifier")
	ErrInvalidISBN           = errors.New("invalid isbn")
	ErrBlankTitle            = errors.New("blank title")
	ErrCopyMetadataConflict  = errors.New("copy already registered with different metadata")
	ErrCopyNotFound          = errors.New("copy not found")
	ErrInvalidLoanID         = errors.New("invalid loan identifier")
	ErrInvalidPatronID       = errors.New("invalid patron identifier")
	ErrInvalidLoanDuration   = errors.New("invalid loan duration")
	ErrCopyAlreadyCheckedOut = errors.New("copy already checked out")
	ErrCopyNotCheckedOut     = errors.New("copy not checked out")
	ErrWrongBorrowerOrLoan   = errors.New("wrong borrower or loan")
	ErrInvalidLateDays       = errors.New("invalid late days")
	ErrInvalidFeeAmount      = errors.New("invalid fee amount")
	ErrInvalidTimestamp      = errors.New("invalid timestamp")

	ErrInvalidReservationID         = errors.New("invalid reservation identifier")
	ErrCopyReservedForAnotherPatron = errors.New("copy reserved for another patron")
	ErrPatronAlreadyReserved        = errors.New("patron already reserved copy")
	ErrReservationConflict          = errors.New("reservation conflict")
	ErrReservationNotFound          = errors.New("reservation not found")
	ErrWrongReservationPatron       = errors.New("wrong reservation patron")
	ErrReservationAlreadyClaimed    = errors.New("reservation already claimed")
	ErrReservationNotReady          = errors.New("reservation not ready")
)
