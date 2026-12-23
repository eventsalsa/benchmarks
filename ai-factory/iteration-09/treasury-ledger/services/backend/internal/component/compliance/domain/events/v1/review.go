package v1

import "time"

// ComplianceReviewRequested records that a high-value settlement requires compliance review.
type ComplianceReviewRequested struct {
	TransferID     string    `json:"transfer_id"`
	CustomerID     string    `json:"customer_id"`
	AmountMinor    int64     `json:"amount_minor"`
	Currency       string    `json:"currency"`
	ThresholdMinor int64     `json:"threshold_minor"`
	SettledAt      time.Time `json:"settled_at"`
	RequestedAt    time.Time `json:"requested_at"`
}

// ComplianceReviewApproved records an approved compliance review decision.
type ComplianceReviewApproved struct {
	TransferID string    `json:"transfer_id"`
	ReviewerID string    `json:"reviewer_id"`
	Reason     string    `json:"reason"`
	DecidedAt  time.Time `json:"decided_at"`
}

// ComplianceReviewRejected records a rejected compliance review decision.
type ComplianceReviewRejected struct {
	TransferID string    `json:"transfer_id"`
	ReviewerID string    `json:"reviewer_id"`
	Reason     string    `json:"reason"`
	DecidedAt  time.Time `json:"decided_at"`
}
