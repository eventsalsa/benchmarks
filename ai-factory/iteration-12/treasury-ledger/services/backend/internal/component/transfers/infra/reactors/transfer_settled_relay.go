package reactors

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

// TransferSettledRelay tails TransferSettled events from the transfers event store
// and publishes the non-sensitive Protobuf integration contract to NATS JetStream.
type TransferSettledRelay struct {
	publisher message.Publisher
}

// NewTransferSettledRelay creates a TransferSettledRelay.
func NewTransferSettledRelay(publisher message.Publisher) *TransferSettledRelay {
	return &TransferSettledRelay{publisher: publisher}
}

// Name returns the unique consumer checkpoint name for this relay.
func (r *TransferSettledRelay) Name() string {
	return "transfers.transfer_settled_relay"
}

// React encodes and publishes TransferSettled without touching encryption keys or PII.
func (r *TransferSettledRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "TransferSettled" {
		return nil
	}
	var ev eventsv1.TransferSettled
	if err := json.Unmarshal(pe.Payload, &ev); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal TransferSettled: %w", err))
	}

	contract := &transferseventsv1.TransferSettled{
		TransferId:           ev.TransferID,
		SourceAccountId:      ev.SourceAccountID,
		DestinationAccountId: ev.DestinationAccountID,
		AmountCents:          ev.AmountCents,
		Currency:             ev.Currency,
		ProviderEventId:      ev.ProviderEventID,
		SettledAt:            timestamppb.New(ev.SettledAt.UTC()),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal TransferSettled contract: %w", err))
	}

	msg := message.NewMessage(pe.EventID.String(), payload)
	msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
	msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
	msg.Metadata.Set(messaging.MetaType, transferseventsv1.TopicTransferSettled)
	msg.Metadata.Set(messaging.MetaBC, "transfers")
	msg.Metadata.Set(messaging.MetaContentType, string(messaging.ContentTypeProtobuf))
	msg.Metadata.Set(messaging.MetaEventID, pe.EventID.String())
	if pe.TraceID.Valid {
		msg.Metadata.Set(messaging.MetaTraceID, pe.TraceID.String)
	}
	if pe.CausationID.Valid {
		msg.Metadata.Set(messaging.MetaCausationID, pe.CausationID.String)
	}
	msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))

	msg.SetContext(context.WithoutCancel(ctx))
	if err := r.publisher.Publish(transferseventsv1.TopicTransferSettled, msg); err != nil {
		return failure.Retryable(fmt.Errorf("publish %s: %w", transferseventsv1.TopicTransferSettled, err))
	}
	return nil
}
