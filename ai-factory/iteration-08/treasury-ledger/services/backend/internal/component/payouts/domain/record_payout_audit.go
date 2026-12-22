package domain

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
)

// AuditIDFor returns the deterministic audit identifier for a payout.
func AuditIDFor(payoutID string) string {
	return "audit-" + payoutID
}

// RecordPayoutAudit records an independent audit snapshot of a queued payout.
type RecordPayoutAudit struct {
	AuditID     string
	PayoutID    string
	ExpenseID   string
	AmountCents int64
	RecordedAt  string
}

// DecideRecordPayoutAudit validates the command and emits PayoutAuditRecorded.
func DecideRecordPayoutAudit(state PayoutAudit, cmd RecordPayoutAudit) ([]any, error) {
	if strings.TrimSpace(cmd.AuditID) == "" ||
		strings.TrimSpace(cmd.PayoutID) == "" ||
		strings.TrimSpace(cmd.ExpenseID) == "" ||
		cmd.AmountCents <= 0 ||
		cmd.AuditID != AuditIDFor(cmd.PayoutID) {
		return nil, ErrInvalidAudit
	}
	if state.Recorded {
		return nil, nil
	}

	return []any{eventsv1.PayoutAuditRecorded{
		AuditID:     cmd.AuditID,
		PayoutID:    cmd.PayoutID,
		ExpenseID:   cmd.ExpenseID,
		AmountCents: cmd.AmountCents,
		RecordedAt:  cmd.RecordedAt,
	}}, nil
}
