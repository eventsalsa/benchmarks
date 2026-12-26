package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/shared"
)

type RequestComplianceReview struct {
	EntryID           uuid.UUID
	TransferID        uuid.UUID
	AmountMinor       int64
	Currency          string
	SettlementRail    string
	SettlementBatchID string
	RequestedAt       time.Time
}

func DecideRequestComplianceReview(state JournalEntry, cmd RequestComplianceReview) ([]any, error) {
	if cmd.EntryID == uuid.Nil() || cmd.TransferID == uuid.Nil() {
		return nil, ErrInvalidJournalEntryInput
	}
	if cmd.AmountMinor <= 0 || !shared.IsSupportedCurrency(cmd.Currency) {
		return nil, ErrInvalidJournalEntryInput
	}
	rail := strings.TrimSpace(cmd.SettlementRail)
	batch := strings.TrimSpace(cmd.SettlementBatchID)
	if rail == "" || batch == "" || cmd.RequestedAt.IsZero() {
		return nil, ErrInvalidJournalEntryInput
	}
	if state.ComplianceStatus == ComplianceStatusPending || state.ComplianceStatus == ComplianceStatusCompleted {
		return nil, nil
	}

	return []any{
		eventsv1.ComplianceReviewRequested{
			EntryID:           cmd.EntryID,
			TransferID:        cmd.TransferID,
			AmountMinor:       cmd.AmountMinor,
			Currency:          cmd.Currency,
			SettlementRail:    rail,
			SettlementBatchID: batch,
			RequestedAt:       cmd.RequestedAt.UTC(),
		},
	}, nil
}
