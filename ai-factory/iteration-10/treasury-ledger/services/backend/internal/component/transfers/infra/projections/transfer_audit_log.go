package projections

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// TransferAuditLogProjection is an async consumer.TxProjection using a redacted codec
// so it never touches encryption_keys or KMS during replays or catch-up runs.
type TransferAuditLogProjection struct {
	codec *persistence.Codec[struct{}]
}

func NewTransferAuditLogProjection(redactedCodec *persistence.Codec[struct{}]) *TransferAuditLogProjection {
	return &TransferAuditLogProjection{codec: redactedCodec}
}

func (p *TransferAuditLogProjection) Name() string {
	return "transfers.audit_log"
}

func (p *TransferAuditLogProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("audit_log decode %s: %w", pe.EventType, err)
	}

	var detail string
	var occurredAt time.Time

	switch ev := decoded.(type) {
	case eventsv1.TransferInitiated:
		detail = fmt.Sprintf("amount=%d %s src=%s dst=%s", ev.AmountMinor, ev.Currency, ev.SourceAccountID, ev.DestinationAccountID)
		occurredAt = ev.InitiatedAt.UTC()
	case eventsv1.TransferSubmitted:
		detail = fmt.Sprintf("provider_reference=%s", ev.ProviderReference)
		occurredAt = ev.SubmittedAt.UTC()
	case eventsv2.TransferSettled:
		detail = fmt.Sprintf("provider_reference=%s rail=%s batch=%s amount=%d %s", ev.ProviderReference, ev.SettlementRail, ev.SettlementBatchID, ev.AmountMinor, ev.Currency)
		occurredAt = ev.SettledAt.UTC()
	case eventsv1.TransferFailed:
		detail = fmt.Sprintf("reason=%s", ev.Reason)
		occurredAt = ev.FailedAt.UTC()
	case eventsv1.TransferCancelled:
		detail = fmt.Sprintf("reason=%s", ev.Reason)
		occurredAt = ev.CancelledAt.UTC()
	case eventsv1.TransferBankingDetailsErased:
		detail = "banking_details_erased"
		occurredAt = ev.ErasedAt.UTC()
	case eventsv1.TransferNotificationDispatched:
		detail = fmt.Sprintf("kind=%s", ev.NotificationKind)
		occurredAt = ev.DispatchedAt.UTC()
	default:
		return nil
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO transfers.transfer_audit_log (transfer_id, event_id, event_type, detail, occurred_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (event_id) DO NOTHING
	`, pe.StreamID, pe.EventID, pe.EventType, detail, occurredAt)
	return err
}
