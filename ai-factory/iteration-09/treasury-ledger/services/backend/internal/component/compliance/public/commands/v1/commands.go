// Package v1 contains version 1 public commands for the compliance context.
package v1

import "time"

// RequestComplianceReview requests a compliance review for a high-value settled transfer.
type RequestComplianceReview struct {
	TransferID     string
	CustomerID     string
	AmountMinor    int64
	Currency       string
	ThresholdMinor int64
	SettledAt      time.Time
	RequestedAt    time.Time
}

// RecordComplianceDecision records an approved or rejected compliance review decision.
type RecordComplianceDecision struct {
	TransferID string
	Decision   string
	Reason     string
	ReviewerID string
	DecidedAt  time.Time
}
