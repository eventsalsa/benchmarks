package domain

import (
	"time"

	eventsv1 "example.com/treasury-ledger/internal/component/compliance/domain/events/v1"
)

// Status is the compliance review lifecycle state.
type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
)

// Decision is a reviewer outcome for a compliance review.
type Decision string

const (
	DecisionApproved Decision = "approved"
	DecisionRejected Decision = "rejected"
)

// ComplianceReview is the aggregate state for one settlement compliance review.
type ComplianceReview struct {
	TransferID     string
	CustomerID     string
	AmountMinor    int64
	Currency       string
	ThresholdMinor int64
	SettledAt      time.Time
	RequestedAt    time.Time
	Status         Status
	Decision       Decision
	Reason         string
	ReviewerID     string
	DecidedAt      time.Time
	Version        int64
}

// InitialComplianceReview creates an empty compliance review state for a stream.
func InitialComplianceReview(id string) ComplianceReview {
	return ComplianceReview{TransferID: id}
}

// EvolveComplianceReview applies a compliance domain event to state.
func EvolveComplianceReview(state ComplianceReview, event any) ComplianceReview {
	switch e := event.(type) {
	case eventsv1.ComplianceReviewRequested:
		state.TransferID = e.TransferID
		state.CustomerID = e.CustomerID
		state.AmountMinor = e.AmountMinor
		state.Currency = e.Currency
		state.ThresholdMinor = e.ThresholdMinor
		state.SettledAt = e.SettledAt
		state.RequestedAt = e.RequestedAt
		state.Status = StatusPending
	case eventsv1.ComplianceReviewApproved:
		state.Status = StatusApproved
		state.Decision = DecisionApproved
		state.Reason = e.Reason
		state.ReviewerID = e.ReviewerID
		state.DecidedAt = e.DecidedAt
	case eventsv1.ComplianceReviewRejected:
		state.Status = StatusRejected
		state.Decision = DecisionRejected
		state.Reason = e.Reason
		state.ReviewerID = e.ReviewerID
		state.DecidedAt = e.DecidedAt
	}
	state.Version++
	return state
}
