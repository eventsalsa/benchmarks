package reactors

import (
	"context"
	"encoding/json"
	"fmt"
	"uuid"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	transfermsg "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
	transfersv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	transfersv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/events/v2"
)

// SettlementOutboxReactor is a consumer.TxReactor that guarantees atomic fan-out:
// when TransferSettled commits (v1 upcast to v2, or native v2), ALL THREE messages:
//  1. transfers.integration.transfer_settled.v1 (legacy non-PII contract)
//  2. transfers.integration.transfer_settled.v2 (upgraded non-PII contract with rail & batch metadata)
//  3. transfers.command.notify_customer_of_settlement.v1 (internal customer notification command)
//
// are written into infrastructure.outbox_messages inside the same PostgreSQL transaction
// as the consumer checkpoint.
type SettlementOutboxReactor struct {
	redactedCodec *persistence.Codec[struct{}]
	logger        watermill.LoggerAdapter
}

func NewSettlementOutboxReactor(redactedCodec *persistence.Codec[struct{}], logger watermill.LoggerAdapter) *SettlementOutboxReactor {
	return &SettlementOutboxReactor{
		redactedCodec: redactedCodec,
		logger:        logger,
	}
}

func (r *SettlementOutboxReactor) Name() string {
	return "transfers.settlement_atomic_outbox"
}

func (r *SettlementOutboxReactor) React(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := r.redactedCodec.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("settlement_outbox decode %s: %w", pe.EventType, err)
	}
	ev, ok := decoded.(eventsv2.TransferSettled)
	if !ok {
		return nil
	}

	outboxPub, err := transfermsg.NewTxOutboxPublisher(tx, r.logger)
	if err != nil {
		return err
	}

	stamp := func(msg *message.Message, kind messaging.Kind, scope messaging.Scope, msgType, contentType string) {
		msg.Metadata.Set(messaging.MetaKind, string(kind))
		msg.Metadata.Set(messaging.MetaScope, string(scope))
		msg.Metadata.Set(messaging.MetaType, msgType)
		msg.Metadata.Set(messaging.MetaBC, "transfers")
		msg.Metadata.Set(messaging.MetaContentType, contentType)
		msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
		msg.Metadata.Set(messaging.MetaEventID, pe.EventID.String())
		if pe.TraceID.String != "" {
			msg.Metadata.Set(messaging.MetaTraceID, pe.TraceID.String)
		}
		if pe.CausationID.Valid {
			msg.Metadata.Set(messaging.MetaCausationID, pe.CausationID.String)
		}
	}

	// 1. Legacy v1 cross-context integration contract (non-PII Protobuf).
	pbV1 := &transfersv1.TransferSettledV1{
		TransferId:           ev.TransferID.String(),
		CustomerId:           ev.CustomerID.String(),
		SourceAccountId:      ev.SourceAccountID,
		DestinationAccountId: ev.DestinationAccountID,
		AmountMinor:          ev.AmountMinor,
		Currency:             ev.Currency,
		ProviderReference:    ev.ProviderReference,
		SettledAt:            timestamppb.New(ev.SettledAt.UTC()),
	}
	pbV1Bytes, err := proto.Marshal(pbV1)
	if err != nil {
		return fmt.Errorf("marshal TransferSettledV1: %w", err)
	}
	msgV1 := message.NewMessage(uuid.NewV7().String(), pbV1Bytes)
	stamp(msgV1, messaging.KindEvent, messaging.ScopeContract, public.TopicTransferSettledV1, "application/protobuf")
	if err := outboxPub.Publish(public.TopicTransferSettledV1, msgV1); err != nil {
		return fmt.Errorf("outbox publish %s: %w", public.TopicTransferSettledV1, err)
	}

	// 2. Upgraded v2 cross-context integration contract (non-PII Protobuf).
	pbV2 := &transfersv2.TransferSettledV2{
		TransferId:            ev.TransferID.String(),
		CustomerId:            ev.CustomerID.String(),
		SourceAccountId:       ev.SourceAccountID,
		DestinationAccountId:  ev.DestinationAccountID,
		AmountMinor:           ev.AmountMinor,
		Currency:              ev.Currency,
		ExternalSettlementRef: ev.ProviderReference,
		SettlementRail:        ev.SettlementRail,
		SettlementBatchId:     ev.SettlementBatchID,
		SettledAt:             timestamppb.New(ev.SettledAt.UTC()),
	}
	pbV2Bytes, err := proto.Marshal(pbV2)
	if err != nil {
		return fmt.Errorf("marshal TransferSettledV2: %w", err)
	}
	msgV2 := message.NewMessage(uuid.NewV7().String(), pbV2Bytes)
	stamp(msgV2, messaging.KindEvent, messaging.ScopeContract, public.TopicTransferSettledV2, "application/protobuf")
	if err := outboxPub.Publish(public.TopicTransferSettledV2, msgV2); err != nil {
		return fmt.Errorf("outbox publish %s: %w", public.TopicTransferSettledV2, err)
	}

	// 3. Internal customer notification command (non-PII JSON).
	cmdBytes, err := json.Marshal(transfermsg.NotifySettlementCommandPayload{
		TransferID:   ev.TransferID.String(),
		DispatchedAt: ev.SettledAt.UTC(),
	})
	if err != nil {
		return fmt.Errorf("marshal NotifySettlementCommandPayload: %w", err)
	}
	cmdMsg := message.NewMessage(uuid.NewV7().String(), cmdBytes)
	stamp(cmdMsg, messaging.KindCommand, messaging.ScopeInternal, public.TopicNotifyCustomerOfSettlementV1, "application/json")
	if err := outboxPub.Publish(public.TopicNotifyCustomerOfSettlementV1, cmdMsg); err != nil {
		return fmt.Errorf("outbox publish %s: %w", public.TopicNotifyCustomerOfSettlementV1, err)
	}

	return nil
}
