package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	eventsv1 "example.com/treasury-ledger/internal/component/compliance/domain/events/v1"
)

const maxReasonLength = 1000

// RecordComplianceDecision records an approved or rejected compliance review decision.
type RecordComplianceDecision struct {
	TransferID string
	Decision   Decision
	Reason     string
	ReviewerID string
	DecidedAt  time.Time
}

// DecideRecordComplianceDecision validates and decides a compliance review outcome.
func DecideRecordComplianceDecision(state ComplianceReview, cmd RecordComplianceDecision) ([]any, error) {
	if state.Status == "" || state.Version == 0 {
		return nil, ErrReviewNotFound
	}
	transferID := strings.TrimSpace(cmd.TransferID)
	stateTransferID := strings.TrimSpace(state.TransferID)
	if transferID == "" || stateTransferID == "" || transferID != stateTransferID {
		return nil, ErrInvalidTransferID
	}
	decision := Decision(strings.TrimSpace(string(cmd.Decision)))
	switch decision {
	case DecisionApproved, DecisionRejected:
	default:
		return nil, ErrInvalidDecision
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		return nil, ErrReasonMissing
	}
	if utf8.RuneCountInString(reason) > maxReasonLength {
		return nil, ErrReasonTooLong
	}
	reviewerID := strings.TrimSpace(cmd.ReviewerID)
	if reviewerID == "" {
		return nil, ErrReviewerMissing
	}
	if state.Status == StatusApproved || state.Status == StatusRejected {
		if state.Decision == decision && state.Reason == reason && state.ReviewerID == reviewerID {
			return nil, nil
		}
		return nil, ErrReviewConflict
	}
	if decision == DecisionApproved {
		return []any{eventsv1.ComplianceReviewApproved{
			TransferID: transferID,
			ReviewerID: reviewerID,
			Reason:     reason,
			DecidedAt:  cmd.DecidedAt,
		}}, nil
	}
	return []any{eventsv1.ComplianceReviewRejected{
		TransferID: transferID,
		ReviewerID: reviewerID,
		Reason:     reason,
		DecidedAt:  cmd.DecidedAt,
	}}, nil
}
