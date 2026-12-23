package httpapi

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	compliancepublic "example.com/treasury-ledger/internal/component/compliance/public"
	compliancecommands "example.com/treasury-ledger/internal/component/compliance/public/commands/v1"
	compliancequeries "example.com/treasury-ledger/internal/component/compliance/public/queries/v1"
	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

// GetComplianceReview implements GET /v1/compliance/reviews/{transfer_id}.
func (h *Handler) GetComplianceReview(ctx context.Context, params ogen.GetComplianceReviewParams) (*ogen.ComplianceReview, error) {
	review, err := query.Execute[compliancequeries.ComplianceReview](ctx, h.queries, compliancequeries.GetComplianceReview{
		TransferID: params.TransferID.String(),
	})
	if err != nil {
		return nil, mapComplianceError(err)
	}
	return toOgenComplianceReview(review)
}

// RecordComplianceDecision implements POST /v1/compliance/reviews/{transfer_id}/decision.
func (h *Handler) RecordComplianceDecision(ctx context.Context, req *ogen.ComplianceReviewDecisionRequest, params ogen.RecordComplianceDecisionParams) (*ogen.ComplianceReview, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, errorResponse(http.StatusUnauthorized, "unauthorized", "missing bearer principal")
	}
	if principal.Role != RoleComplianceReviewer {
		return nil, errorResponse(http.StatusForbidden, "forbidden", "authenticated principal lacks required role")
	}
	err := h.commands.Dispatch(ctx, compliancecommands.RecordComplianceDecision{
		TransferID: params.TransferID.String(),
		Decision:   string(req.Decision),
		Reason:     req.Reason,
		ReviewerID: principal.PrincipalID,
		DecidedAt:  h.clock().UTC(),
	})
	if err != nil {
		return nil, mapComplianceError(err)
	}
	review, err := query.Execute[compliancequeries.ComplianceReview](ctx, h.queries, compliancequeries.GetComplianceReview{
		TransferID: params.TransferID.String(),
	})
	if err != nil {
		return nil, mapComplianceError(err)
	}
	return toOgenComplianceReview(review)
}

func mapComplianceError(err error) error {
	switch {
	case errors.Is(err, compliancepublic.ErrReviewNotFound):
		return errorResponse(http.StatusNotFound, "compliance_review_not_found", "compliance review not found")
	case errors.Is(err, compliancepublic.ErrInvalidDecision):
		return errorResponse(http.StatusUnprocessableEntity, "invalid_decision", "decision must be approved or rejected")
	case errors.Is(err, compliancepublic.ErrReasonMissing):
		return errorResponse(http.StatusUnprocessableEntity, "reason_required", "reason is required")
	case errors.Is(err, compliancepublic.ErrReasonTooLong):
		return errorResponse(http.StatusUnprocessableEntity, "reason_too_long", "reason exceeds 1000 characters")
	case errors.Is(err, compliancepublic.ErrReviewConflict):
		return errorResponse(http.StatusConflict, "compliance_review_conflict", "conflicting compliance review decision")
	case errors.Is(err, compliancepublic.ErrInvalidTransferID):
		return errorResponse(http.StatusBadRequest, "invalid_transfer_id", "transfer identifier is invalid")
	default:
		if command.IsRejected(err) {
			return errorResponse(http.StatusUnprocessableEntity, "compliance_decision_rejected", "compliance review decision was rejected")
		}
		return errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func toOgenComplianceReview(review compliancequeries.ComplianceReview) (*ogen.ComplianceReview, error) {
	transferID, err := uuid.Parse(review.TransferID)
	if err != nil {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	customerID, err := uuid.Parse(review.CustomerID)
	if err != nil {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	status, ok := complianceReviewStatus(review.Status)
	if !ok {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	out := &ogen.ComplianceReview{
		TransferID:     transferID,
		CustomerID:     customerID,
		AmountMinor:    review.AmountMinor,
		Currency:       review.Currency,
		ThresholdMinor: review.ThresholdMinor,
		Status:         status,
		SettledAt:      review.SettledAt,
		RequestedAt:    review.RequestedAt,
	}
	if review.Reason != nil {
		out.Reason = ogen.OptNilString{Value: *review.Reason, Set: true}
	} else {
		out.Reason.SetToNull()
	}
	if review.ReviewerID != nil {
		out.ReviewerID = ogen.OptNilString{Value: *review.ReviewerID, Set: true}
	} else {
		out.ReviewerID.SetToNull()
	}
	if review.DecidedAt != nil {
		out.DecidedAt = ogen.OptNilDateTime{Value: *review.DecidedAt, Set: true}
	} else {
		out.DecidedAt.SetToNull()
	}
	return out, nil
}

func complianceReviewStatus(status string) (ogen.ComplianceReviewStatus, bool) {
	switch status {
	case "pending":
		return ogen.ComplianceReviewStatusPending, true
	case "approved":
		return ogen.ComplianceReviewStatusApproved, true
	case "rejected":
		return ogen.ComplianceReviewStatusRejected, true
	default:
		return "", false
	}
}
