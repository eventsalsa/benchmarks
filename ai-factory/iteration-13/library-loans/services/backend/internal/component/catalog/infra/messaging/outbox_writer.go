// Package messaging implements catalog outbound ACL translation and transactional outbox writing.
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

	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
	pubevents "github.com/example/library-loans/services/backend/internal/component/catalog/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

const (
	// OutboxMessagesTable holds catalog transactional outbox messages.
	OutboxMessagesTable = "catalog.outbox_messages"
	// OutboxOffsetsTable holds catalog forwarder offsets.
	OutboxOffsetsTable = "catalog.outbox_offsets"
	// ForwarderTopic is the internal Watermill forwarder envelope topic.
	ForwarderTopic = "catalog.outbox.forward"
)

// OutboxWriter writes catalog integration contracts inside the copy write transaction.
type OutboxWriter struct {
	Logger watermill.LoggerAdapter
}

// Write maps Copy domain events to Protobuf integration contracts and inserts into outbox.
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
			BC:          "catalog",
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
	case events.CopyAdded:
		return public.TopicCopyAddedV1, &pubevents.CopyAdded{
			CopyId:  e.CopyID,
			BookId:  e.BookID,
			Barcode: e.Barcode,
			AddedAt: timestamppb.New(e.AddedAt),
		}, nil
	case events.CopyRestocked:
		loanID := ""
		if e.LoanID != nil {
			loanID = *e.LoanID
		}
		return public.TopicCopyRestockedV1, &pubevents.CopyRestocked{
			CopyId:      e.CopyID,
			LoanId:      loanID,
			RestockedAt: timestamppb.New(e.RestockedAt),
		}, nil
	case events.CopyQuarantined:
		loanID := ""
		if e.LoanID != nil {
			loanID = *e.LoanID
		}
		return public.TopicCopyQuarantinedV1, &pubevents.CopyQuarantined{
			CopyId:        e.CopyID,
			LoanId:        loanID,
			Reason:        e.Reason,
			QuarantinedAt: timestamppb.New(e.QuarantinedAt),
		}, nil
	case events.CopyQuarantineReleased:
		return public.TopicCopyRestockedV1, &pubevents.CopyRestocked{
			CopyId:      e.CopyID,
			RestockedAt: timestamppb.New(e.ReleasedAt),
		}, nil
	case events.CopyRetired:
		return public.TopicCopyRetiredV1, &pubevents.CopyRetired{
			CopyId:    e.CopyID,
			Reason:    e.Reason,
			RetiredAt: timestamppb.New(e.RetiredAt),
		}, nil
	case events.CopyCheckedOut:
		return "", nil, nil
	default:
		return "", nil, fmt.Errorf("catalog outbox: unexpected event type %T", ev)
	}
}
