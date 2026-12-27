// Package messaging implements patrons outbound ACL translation and transactional outbox writing.
package messaging

import (
	"context"
	"fmt"
	"strconv"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
	pubevents "github.com/example/library-loans/services/backend/internal/component/patrons/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

const (
	// OutboxMessagesTable holds patrons transactional outbox messages.
	OutboxMessagesTable = "patrons.outbox_messages"
	// OutboxOffsetsTable holds patrons forwarder offsets.
	OutboxOffsetsTable = "patrons.outbox_offsets"
	// ForwarderTopic is the internal Watermill forwarder envelope topic.
	ForwarderTopic = "patrons.outbox.forward"
)

// OutboxWriter writes non-PII patrons integration contracts inside the aggregate write transaction.
type OutboxWriter struct {
	Logger watermill.LoggerAdapter
}

// Write translates settled patrons domain events to Protobuf integration events and inserts into outbox.
func (w OutboxWriter) Write(ctx context.Context, tx pgx.Tx, _ string, sourceVersion int64, emitted []any) error {
	pub, err := msgkit.NewTxOutboxPublisher(tx, OutboxMessagesTable, ForwarderTopic, w.Logger)
	if err != nil {
		return err
	}
	var extra map[string]string
	if sourceVersion > 0 {
		extra = map[string]string{msgkit.SourceVersionHeader: strconv.FormatInt(sourceVersion, 10)}
	}
	for _, ev := range emitted {
		topic, msg, err := mapIntegrationEvent(ev)
		if err != nil {
			return err
		}
		if topic == "" || msg == nil {
			continue
		}
		payload, err := proto.Marshal(msg)
		if err != nil {
			return fmt.Errorf("marshal %s: %w", topic, err)
		}
		eventID := uuid.NewString()
		env := cqrsmsg.Envelope{
			Kind:        cqrsmsg.KindEvent,
			Scope:       cqrsmsg.ScopeContract,
			Type:        topic,
			BC:          "patrons",
			ContentType: cqrsmsg.ContentTypeProtobuf,
			EventID:     eventID,
			Encryption:  cqrsmsg.EncryptionNone,
		}
		if err := msgkit.PublishEnvelope(ctx, pub, topic, eventID, env, payload, extra); err != nil {
			return fmt.Errorf("publish outbox %s: %w", topic, err)
		}
	}
	return nil
}

func mapIntegrationEvent(ev any) (string, proto.Message, error) {
	switch e := ev.(type) {
	case events.PatronRegistered:
		return public.TopicPatronRegisteredV1, &pubevents.PatronRegistered{
			PatronId:         e.PatronID,
			MembershipNumber: e.MembershipNumber,
			RegisteredAt:     timestamppb.New(e.RegisteredAt),
		}, nil
	case events.PatronSuspended:
		return public.TopicPatronSuspendedV1, &pubevents.PatronSuspended{
			PatronId:    e.PatronID,
			Reason:      e.Reason,
			SuspendedAt: timestamppb.New(e.SuspendedAt),
		}, nil
	case events.PatronReinstated:
		return public.TopicPatronReinstatedV1, &pubevents.PatronReinstated{
			PatronId:     e.PatronID,
			ReinstatedAt: timestamppb.New(e.ReinstatedAt),
		}, nil
	case events.PatronErased:
		return public.TopicPatronErasedV1, &pubevents.PatronErased{
			PatronId: e.PatronID,
			ErasedAt: timestamppb.New(e.ErasedAt),
		}, nil
	case events.PatronContactUpdated:
		// Contact PII is never emitted on integration contracts.
		return "", nil, nil
	default:
		return "", nil, fmt.Errorf("patrons outbox: unexpected event type %T", ev)
	}
}
