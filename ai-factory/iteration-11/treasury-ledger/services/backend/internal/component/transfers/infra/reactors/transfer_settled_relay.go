package reactors

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	publiceventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

// TransferSettledRelay relays committed TransferSettled events to NATS JetStream
// and records non-sensitive customer settlement notifications.
type TransferSettledRelay struct {
	pool      *pgxpool.Pool
	codec     *persistence.EventCodecAdapter
	publisher message.Publisher
	logger    *slog.Logger
}

// NewTransferSettledRelay constructs a TransferSettledRelay.
func NewTransferSettledRelay(
	pool *pgxpool.Pool,
	codec *persistence.EventCodecAdapter,
	publisher message.Publisher,
	logger *slog.Logger,
) *TransferSettledRelay {
	return &TransferSettledRelay{
		pool:      pool,
		codec:     codec,
		publisher: publisher,
		logger:    logger,
	}
}

// Name returns the consumer handler name.
func (r *TransferSettledRelay) Name() string {
	return "transfers.transfer_settled_relay"
}

// React handles a single persisted TransferSettled event.
// Ignores TransferInitiated and TransferFailed (never decrypts sensitive fields here).
func (r *TransferSettledRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "TransferSettled" {
		return nil
	}
	decoded, err := r.codec.Decode(ctx, r.pool, []store.PersistedEvent{pe})
	if err != nil {
		r.logger.Error("failed to decode TransferSettled", "event_id", pe.EventID.String(), "error", err)
		return fmt.Errorf("decode TransferSettled: %w", err)
	}
	ev, ok := decoded[0].(eventsv1.TransferSettled)
	if !ok {
		return fmt.Errorf("unexpected decoded type %T for TransferSettled", decoded[0])
	}

	contract := &publiceventsv1.TransferSettled{
		TransferId:           ev.TransferID.String(),
		SourceAccountId:      ev.SourceAccountID.String(),
		DestinationAccountId: ev.DestinationAccountID.String(),
		AmountCents:          ev.AmountCents,
		Currency:             ev.Currency,
		ProviderReference:    ev.ProviderReference,
		SettledAt:            timestamppb.New(ev.SettledAt.UTC()),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal TransferSettled contract: %w", err)
	}

	msg := message.NewMessage(watermill.NewUUID(), payload)
	msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
	msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
	msg.Metadata.Set(messaging.MetaType, public.TopicTransferSettledV1)
	msg.Metadata.Set(messaging.MetaBC, "transfers")
	msg.Metadata.Set(messaging.MetaContentType, string(messaging.ContentTypeProtobuf))
	msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
	msg.Metadata.Set(messaging.MetaEventID, pe.EventID.String())
	if pe.TraceID.Valid {
		msg.Metadata.Set(messaging.MetaTraceID, pe.TraceID.String)
	}
	if pe.CausationID.Valid {
		msg.Metadata.Set(messaging.MetaCausationID, pe.CausationID.String)
	}

	if err := r.publisher.Publish(public.TopicTransferSettledV1, msg); err != nil {
		return fmt.Errorf("publish %s: %w", public.TopicTransferSettledV1, err)
	}

	// CustomerNotificationPolicy: record non-sensitive settlement notification.
	if _, err := r.pool.Exec(ctx, `
		INSERT INTO transfers.notification_logs (transfer_id, amount_cents, currency, provider_reference, notified_at)
		VALUES ($1::uuid, $2, $3, $4, NOW())
		ON CONFLICT (transfer_id) DO NOTHING
	`, ev.TransferID.String(), ev.AmountCents, ev.Currency, ev.ProviderReference); err != nil {
		return fmt.Errorf("record notification log: %w", err)
	}

	r.logger.Info("relayed transfer settlement and emitted notification",
		"transfer_id", ev.TransferID.String(),
		"amount_cents", ev.AmountCents,
		"currency", ev.Currency,
		"provider_reference", ev.ProviderReference,
	)
	return nil
}
