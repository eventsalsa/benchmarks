package domain

import "errors"

// Domain sentinel errors for the transfers bounded context.
var (
	ErrInvalidTransfer     = errors.New("transfers: invalid transfer request")
	ErrAlreadyExists       = errors.New("transfers: transfer already exists")
	ErrTransferNotFound    = errors.New("transfers: transfer not found")
	ErrAlreadySettled      = errors.New("transfers: transfer already settled")
	ErrAlreadyFailed       = errors.New("transfers: transfer already failed")
	ErrSettlementConflict  = errors.New("transfers: conflicting provider event id")
	ErrInvalidProviderCall = errors.New("transfers: invalid provider callback")
)
