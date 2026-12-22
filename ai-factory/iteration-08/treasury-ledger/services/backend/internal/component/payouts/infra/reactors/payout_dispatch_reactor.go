package reactors

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/store"

	"treasury-ledger/backend/internal/component/payouts/domain"
	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
	"treasury-ledger/backend/internal/component/payouts/infra/messaging"
	"treasury-ledger/backend/internal/component/payouts/infra/persistence"
	publiccommands "treasury-ledger/backend/internal/component/payouts/public/commands"
)

// PayoutDispatchReactor implements consumer.TxReactor for the PayoutDispatchPolicy.
type PayoutDispatchReactor struct {
	logger watermill.LoggerAdapter
	policy domain.PayoutDispatchPolicy
}

var _ consumer.TxReactor = (*PayoutDispatchReactor)(nil)

// NewPayoutDispatchReactor constructs the multi-command outbox TxReactor.
func NewPayoutDispatchReactor(logger watermill.LoggerAdapter) *PayoutDispatchReactor {
	return &PayoutDispatchReactor{logger: logger}
}

// Name returns the unique consumer handler name.
func (r *PayoutDispatchReactor) Name() string {
	return "payout_dispatch_policy"
}

// React writes PrepareBankSubmission and RecordPayoutAudit into public.outbox_messages inside tx.
func (r *PayoutDispatchReactor) React(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := persistence.FromESEventAs[any](event)
	if err != nil {
		return failure.Permanent(err)
	}

	queued, err := upcastPayoutQueued(decoded)
	if err != nil {
		return failure.Permanent(err)
	}

	prepareCmd, auditCmd := r.policy.OnPayoutQueued(queued)
	publisher, err := messaging.NewTxOutboxPublisher(tx, r.logger)
	if err != nil {
		return err
	}

	traceID := ""
	if event.TraceID.Valid {
		traceID = event.TraceID.String
	}
	causationID := event.EventID.String()

	prepareMsg, err := messaging.NewOutboxCommandMessage(
		ctx,
		"PrepareBankSubmission",
		publiccommands.PrepareBankSubmission{
			PayoutID:   prepareCmd.PayoutID,
			PreparedAt: prepareCmd.PreparedAt,
		},
		traceID,
		causationID,
	)
	if err != nil {
		return err
	}
	if err := publisher.Publish(messaging.TopicPrepareBankSubmission, prepareMsg); err != nil {
		return err
	}

	auditMsg, err := messaging.NewOutboxCommandMessage(
		ctx,
		"RecordPayoutAudit",
		publiccommands.RecordPayoutAudit{
			AuditID:     auditCmd.AuditID,
			PayoutID:    auditCmd.PayoutID,
			ExpenseID:   auditCmd.ExpenseID,
			AmountCents: auditCmd.AmountCents,
			RecordedAt:  auditCmd.RecordedAt,
		},
		traceID,
		causationID,
	)
	if err != nil {
		return err
	}
	return publisher.Publish(messaging.TopicRecordPayoutAudit, auditMsg)
}

func upcastPayoutQueued(decoded any) (eventsv2.PayoutQueued, error) {
	switch ev := decoded.(type) {
	case eventsv1.PayoutQueued:
		return (eventsv2.PayoutQueued{}).UpcastFrom(ev)
	case eventsv2.PayoutQueued:
		return ev.WithDefaults(), nil
	default:
		return eventsv2.PayoutQueued{}, fmt.Errorf("unexpected queued payout event type %T", decoded)
	}
}
