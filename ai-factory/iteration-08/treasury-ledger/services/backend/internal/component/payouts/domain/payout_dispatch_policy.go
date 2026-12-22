package domain

import eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"

// PayoutDispatchPolicy fans a queued payout out into independent preparation and audit commands.
type PayoutDispatchPolicy struct{}

// OnPayoutQueued returns the PrepareBankSubmission and RecordPayoutAudit commands.
func (PayoutDispatchPolicy) OnPayoutQueued(event eventsv2.PayoutQueued) (PrepareBankSubmission, RecordPayoutAudit) {
	prepare := PrepareBankSubmission{
		PayoutID:   event.PayoutID,
		PreparedAt: event.QueuedAt,
	}
	audit := RecordPayoutAudit{
		AuditID:     AuditIDFor(event.PayoutID),
		PayoutID:    event.PayoutID,
		ExpenseID:   event.ExpenseID,
		AmountCents: event.AmountCents,
		RecordedAt:  event.QueuedAt,
	}
	return prepare, audit
}
