package domain

import "errors"

var (
	ErrInvalidAmount          = errors.New("invalid amount")
	ErrInvalidCurrency        = errors.New("invalid currency")
	ErrEmptyDescription       = errors.New("empty description")
	ErrExpenseAlreadyExists   = errors.New("expense already exists")
	ErrExpenseNotFound        = errors.New("expense not found")
	ErrExpenseNotPending      = errors.New("expense not pending")
	ErrWrongEmployee          = errors.New("wrong employee")
	ErrEmptyMerchant          = errors.New("empty merchant")
	ErrDuplicateLineConflict  = errors.New("duplicate line conflict")
	ErrTotalExceedsLimit      = errors.New("total exceeds limit")
	ErrSelfApprovalForbidden  = errors.New("self approval forbidden")
	ErrExpenseAlreadyRejected = errors.New("expense already rejected")
	ErrSelfRejectionForbidden = errors.New("self rejection forbidden")
	ErrEmptyReason            = errors.New("empty reason")
	ErrExpenseAlreadyApproved = errors.New("expense already approved")
	ErrInvalidCostCenter      = errors.New("invalid cost center")
)
