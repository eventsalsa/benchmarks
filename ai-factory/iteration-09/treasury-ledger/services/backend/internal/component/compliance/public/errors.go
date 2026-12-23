// Package public contains the published contracts and sentinel errors of compliance.
package public

import "errors"

// Public sentinel errors used by delivery adapters.
var (
	ErrInvalidTransferID = errors.New("invalid transfer id")
	ErrInvalidDecision   = errors.New("invalid decision")
	ErrReasonMissing     = errors.New("decision reason is required")
	ErrReasonTooLong     = errors.New("decision reason is too long")
	ErrReviewNotFound    = errors.New("compliance review not found")
	ErrReviewConflict    = errors.New("conflicting compliance review decision")
)
