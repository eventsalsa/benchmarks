package domain

import (
	"strings"
	"time"

	eventsv1 "example.com/treasury-ledger/internal/component/compliance/domain/events/v1"
)

// RequestComplianceReview requests a compliance review for a high-value settlement.
type RequestComplianceReview struct {
	TransferID     string
	CustomerID     string
	AmountMinor    int64
	Currency       string
	ThresholdMinor int64
	SettledAt      time.Time
	RequestedAt    time.Time
}

// DecideRequestComplianceReview validates and decides a compliance review request.
func DecideRequestComplianceReview(state ComplianceReview, cmd RequestComplianceReview) ([]any, error) {
	if state.Status != "" || state.Version > 0 {
		return nil, nil
	}
	transferID := strings.TrimSpace(cmd.TransferID)
	stateTransferID := strings.TrimSpace(state.TransferID)
	if transferID == "" || stateTransferID == "" || transferID != stateTransferID {
		return nil, ErrInvalidTransferID
	}
	customerID := strings.TrimSpace(cmd.CustomerID)
	if customerID == "" {
		return nil, ErrInvalidCustomerID
	}
	if cmd.AmountMinor <= 0 {
		return nil, ErrInvalidAmount
	}
	if !validCurrency(cmd.Currency) {
		return nil, ErrInvalidCurrency
	}
	if cmd.ThresholdMinor <= 0 {
		return nil, ErrInvalidThreshold
	}
	if cmd.AmountMinor < cmd.ThresholdMinor {
		return nil, ErrNotHighValue
	}
	return []any{eventsv1.ComplianceReviewRequested{
		TransferID:     transferID,
		CustomerID:     customerID,
		AmountMinor:    cmd.AmountMinor,
		Currency:       cmd.Currency,
		ThresholdMinor: cmd.ThresholdMinor,
		SettledAt:      cmd.SettledAt,
		RequestedAt:    cmd.RequestedAt,
	}}, nil
}
