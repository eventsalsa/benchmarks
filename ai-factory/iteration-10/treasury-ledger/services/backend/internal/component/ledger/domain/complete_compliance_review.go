package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

type CompleteComplianceReview struct {
	EntryID     uuid.UUID
	Decision    string
	Notes       string
	CompletedAt time.Time
}

func DecideCompleteComplianceReview(state JournalEntry, cmd CompleteComplianceReview) ([]any, error) {
	if cmd.EntryID == uuid.Nil() || cmd.CompletedAt.IsZero() {
		return nil, ErrInvalidJournalEntryInput
	}
	decision := strings.ToLower(strings.TrimSpace(cmd.Decision))
	if decision != "approved" && decision != "flagged" {
		return nil, ErrInvalidJournalEntryInput
	}
	if state.ComplianceStatus == ComplianceStatusNone {
		return nil, ErrJournalEntryNotFound
	}
	if state.ComplianceStatus == ComplianceStatusCompleted {
		if state.ComplianceDecision == decision {
			return nil, nil
		}
		return nil, ErrInvalidJournalEntryState
	}

	return []any{
		eventsv1.ComplianceReviewCompleted{
			EntryID:     cmd.EntryID,
			TransferID:  state.TransferID,
			Decision:    decision,
			Notes:       strings.TrimSpace(cmd.Notes),
			CompletedAt: cmd.CompletedAt.UTC(),
		},
	}, nil
}
