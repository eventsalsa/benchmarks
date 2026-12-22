package domain

import "errors"

var (
	// ErrInvalidExpense indicates a submit command with missing fields or an out-of-range amount.
	ErrInvalidExpense = errors.New("expenses: invalid expense")
	// ErrExpenseAlreadyExists indicates a conflicting re-submission for an existing expense id.
	ErrExpenseAlreadyExists = errors.New("expenses: expense already exists")
	// ErrExpenseNotFound indicates no expense exists for the requested identifier.
	ErrExpenseNotFound = errors.New("expenses: expense not found")
	// ErrExpenseFinalized indicates an operation attempted on an approved or rejected expense.
	ErrExpenseFinalized = errors.New("expenses: expense finalized")
	// ErrInvalidReceipt indicates a receipt command with missing fields.
	ErrInvalidReceipt = errors.New("expenses: invalid receipt")
	// ErrInvalidApprover indicates an approval or rejection command with a blank approver.
	ErrInvalidApprover = errors.New("expenses: invalid approver")
	// ErrSelfApprovalForbidden indicates a submitter attempted to approve or reject their own expense.
	ErrSelfApprovalForbidden = errors.New("expenses: self-approval forbidden")
	// ErrReceiptRequired indicates an approval above the threshold without any attached receipt.
	ErrReceiptRequired = errors.New("expenses: receipt required")
	// ErrInvalidReason indicates a rejection command with a blank reason.
	ErrInvalidReason = errors.New("expenses: invalid reason")
)
