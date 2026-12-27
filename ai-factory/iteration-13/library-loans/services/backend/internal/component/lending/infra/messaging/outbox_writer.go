// Package messaging implements lending outbound ACL translation and transactional outbox writing.
package messaging

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/lending/public"
	pubevents "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

const (
	// OutboxMessagesTable holds lending transactional outbox messages.
	OutboxMessagesTable = "lending.outbox_messages"
	// OutboxOffsetsTable holds lending forwarder offsets.
	OutboxOffsetsTable = "lending.outbox_offsets"
	// ForwarderTopic is the internal Watermill forwarder envelope topic.
	ForwarderTopic = "lending.outbox.forward"
)

// OutboxWriter writes lending integration contracts inside the loan write transaction.
type OutboxWriter struct {
	Logger watermill.LoggerAdapter
}

// Write maps Loan domain events to Protobuf integration contracts and inserts into outbox.
func (w OutboxWriter) Write(ctx context.Context, tx pgx.Tx, _ string, emitted []any) error {
	pub, err := msgkit.NewTxOutboxPublisher(tx, OutboxMessagesTable, ForwarderTopic, w.Logger)
	if err != nil {
		return err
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
			BC:          "lending",
			ContentType: cqrsmsg.ContentTypeProtobuf,
			EventID:     eventID,
			Encryption:  cqrsmsg.EncryptionNone,
		}
		if err := msgkit.PublishEnvelope(ctx, pub, topic, eventID, env, payload); err != nil {
			return fmt.Errorf("publish outbox %s: %w", topic, err)
		}
	}
	return nil
}

func mapIntegrationEvent(ev any) (string, proto.Message, error) {
	switch e := ev.(type) {
	case events.LoanCheckedOut:
		return public.TopicLoanCheckedOutV1, &pubevents.LoanCheckedOut{
			LoanId:       e.LoanID,
			PatronId:     e.PatronID,
			CopyId:       e.CopyID,
			CheckedOutAt: timestamppb.New(e.CheckedOutAt),
			DueAt:        timestamppb.New(e.DueAt),
		}, nil
	case events.LoanReturned:
		notes := ""
		if e.Notes != nil {
			notes = *e.Notes
		}
		return public.TopicLoanReturnedV1, &pubevents.LoanReturned{
			LoanId:      e.LoanID,
			PatronId:    e.PatronID,
			CopyId:      e.CopyID,
			ReturnedAt:  timestamppb.New(e.ReturnedAt),
			DueAt:       timestamppb.New(e.DueAt),
			Condition:   e.Condition,
			OverdueDays: e.OverdueDays,
			Notes:       notes,
		}, nil
	default:
		return "", nil, fmt.Errorf("lending outbox: unexpected event type %T", ev)
	}
}
