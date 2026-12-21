package domain

import "errors"

var (
	ErrInvalidExpenseID        = errors.New("invalid expense id")
	ErrInvalidEmployeeID       = errors.New("invalid employee id")
	ErrAmountMustBePositive    = errors.New("amount must be positive")
	ErrUnsupportedCurrency     = errors.New("unsupported currency")
	ErrDescriptionRequired     = errors.New("description required")
	ErrExpenseAlreadySubmitted = errors.New("expense already submitted")

	ErrExpenseNotFound         = errors.New("expense not found")
	ErrExpenseNotPending       = errors.New("expense not pending")
	ErrWrongEmployee           = errors.New("wrong employee")
	ErrInvalidReceiptID        = errors.New("invalid receipt id")
	ErrFilenameRequired        = errors.New("filename required")
	ErrInvalidApproverID       = errors.New("invalid approver id")
	ErrSelfApprovalForbidden   = errors.New("self-approval forbidden")
	ErrExpenseAlreadyApproved  = errors.New("expense already approved")
	ErrExpenseAlreadyRejected  = errors.New("expense already rejected")
	ErrRejectionReasonRequired = errors.New("rejection reason required")
)
