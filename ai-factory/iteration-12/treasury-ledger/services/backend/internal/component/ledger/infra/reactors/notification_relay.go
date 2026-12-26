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

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	ledgereventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
)

// NotificationRelay tails JournalEntryPosted events from the ledger event store
// and publishes NotificationRequested strictly after the balanced entry commits.
type NotificationRelay struct {
	publisher message.Publisher
}

// NewNotificationRelay creates a NotificationRelay.
func NewNotificationRelay(publisher message.Publisher) *NotificationRelay {
	return &NotificationRelay{publisher: publisher}
}

// Name returns the unique consumer checkpoint name for this relay.
func (r *NotificationRelay) Name() string {
	return "ledger.notification_relay"
}

// React encodes and publishes NotificationRequested without touching encryption keys or PII.
func (r *NotificationRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "JournalEntryPosted" {
		return nil
	}
	var ev eventsv1.JournalEntryPosted
	if err := json.Unmarshal(pe.Payload, &ev); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal JournalEntryPosted: %w", err))
	}

	contract := &ledgereventsv1.NotificationRequested{
		EntryId:              ev.EntryID,
		TransferId:           ev.TransferID,
		SourceAccountId:      ev.SourceAccountID,
		DestinationAccountId: ev.DestinationAccountID,
		AmountCents:          ev.AmountCents,
		Currency:             ev.Currency,
		PostedAt:             timestamppb.New(ev.PostedAt.UTC()),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal NotificationRequested contract: %w", err))
	}

	msg := message.NewMessage(pe.EventID.String(), payload)
	msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
	msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
	msg.Metadata.Set(messaging.MetaType, ledgereventsv1.TopicNotificationRequested)
	msg.Metadata.Set(messaging.MetaBC, "ledger")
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
	if err := r.publisher.Publish(ledgereventsv1.TopicNotificationRequested, msg); err != nil {
		return failure.Retryable(fmt.Errorf("publish %s: %w", ledgereventsv1.TopicNotificationRequested, err))
	}
	return nil
}
