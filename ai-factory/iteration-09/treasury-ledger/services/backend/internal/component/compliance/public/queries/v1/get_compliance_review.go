// Package v1 contains version 1 public queries for the compliance context.
package v1

import "time"

// GetComplianceReview reads one compliance review by transfer identifier.
type GetComplianceReview struct {
	TransferID string
}

// ComplianceReview is the compliance review read model.
type ComplianceReview struct {
	TransferID     string
	CustomerID     string
	AmountMinor    int64
	Currency       string
	ThresholdMinor int64
	Status         string
	Reason         *string
	ReviewerID     *string
	SettledAt      time.Time
	RequestedAt    time.Time
	DecidedAt      *time.Time
}
