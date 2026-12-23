package domain

import "errors"

// Business refusals for the compliance context.
var (
	ErrInvalidTransferID      = errors.New("compliance: transfer identifier must be non-empty and consistent")
	ErrInvalidCustomerID      = errors.New("compliance: customer identifier is required")
	ErrInvalidAmount          = errors.New("compliance: amount must be positive")
	ErrInvalidCurrency        = errors.New("compliance: currency must be three uppercase letters")
	ErrInvalidThreshold       = errors.New("compliance: high-value threshold must be positive")
	ErrNotHighValue           = errors.New("compliance: settlement is below the high-value threshold")
	ErrReviewNotFound         = errors.New("compliance: review not found")
	ErrInvalidDecision        = errors.New("compliance: decision must be approved or rejected")
	ErrReasonMissing          = errors.New("compliance: decision reason is required")
	ErrReasonTooLong          = errors.New("compliance: decision reason exceeds 1000 characters")
	ErrReviewerMissing        = errors.New("compliance: reviewer identity is required")
	ErrReviewConflict         = errors.New("compliance: conflicting terminal decision")
	ErrInvalidThresholdConfig = errors.New("compliance: invalid threshold configuration")
)
