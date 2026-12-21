package messaging

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	eventsalsa "eventsalsa.dev/cqrs"

	domainv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
)

// ForwarderTopic is the single SQL table relay topic consumed by the forwarder.
const ForwarderTopic = "lending_outbox"

// OutboxWriter implements persistence.OutboxWriter using the Watermill SQL
// outbox wrapped by forwarder.NewPublisher inside the caller's pgx.Tx.
type OutboxWriter struct {
	logger watermill.LoggerAdapter
}

// NewOutboxWriter constructs the transactional SQL outbox writer.
func NewOutboxWriter(logger watermill.LoggerAdapter) *OutboxWriter {
	return &OutboxWriter{logger: logger}
}

// WriteEvent encodes published contract/internal events into Protobuf and
// stages them in watermill_outbox inside tx.
func (w *OutboxWriter) WriteEvent(ctx context.Context, tx pgx.Tx, event domainv1.Event, metadata map[string]string) error {
	switch ev := event.(type) {
	case domainv1.LoanReturned:
		return w.writeLoanReturned(ctx, tx, ev, metadata)
	case domainv1.LateReturnRecorded:
		return w.writeLateReturnRecorded(ctx, tx, ev, metadata)
	case domainv1.ReservationClaimRequested:
		return w.writeReservationClaimRequested(ctx, tx, ev, metadata)
	case domainv1.LateFeeAssessed:
		return w.writeLateFeeAssessed(ctx, tx, ev, metadata)
	case domainv1.CopyRegistered,
		domainv1.CopyCheckedOut,
		domainv1.ReservationPlaced,
		domainv1.ReservationCancelled,
		domainv1.ReservationReady,
		domainv1.ReservationQueueEmpty,
		domainv1.ReservationClaimed:
		return nil
	default:
		return fmt.Errorf("unsupported domain event type %T", event)
	}
}

func (w *OutboxWriter) writeLoanReturned(ctx context.Context, tx pgx.Tx, event domainv1.LoanReturned, metadata map[string]string) error {
	payload, err := proto.Marshal(&publiceventsv1.LoanReturnedEvent{
		EventId:    eventID(metadata),
		CopyId:     event.CopyID,
		LoanId:     event.LoanID,
		PatronId:   event.PatronID,
		ReturnedAt: event.ReturnedAt,
		DueAt:      event.DueAt,
		LateDays:   event.LateDays,
	})
	if err != nil {
		return err
	}
	return w.write(ctx, tx, publiceventsv1.TopicLoanReturnedV1, payload, metadata)
}

func (w *OutboxWriter) writeLateReturnRecorded(ctx context.Context, tx pgx.Tx, event domainv1.LateReturnRecorded, metadata map[string]string) error {
	payload, err := proto.Marshal(&publiceventsv1.LateReturnRecordedEvent{
		EventId:    eventID(metadata),
		CopyId:     event.CopyID,
		LoanId:     event.LoanID,
		PatronId:   event.PatronID,
		LateDays:   event.LateDays,
		ReturnedAt: event.ReturnedAt,
	})
	if err != nil {
		return err
	}
	return w.write(ctx, tx, publiceventsv1.TopicLateReturnRecordedV1, payload, metadata)
}

func (w *OutboxWriter) writeReservationClaimRequested(ctx context.Context, tx pgx.Tx, event domainv1.ReservationClaimRequested, metadata map[string]string) error {
	payload, err := proto.Marshal(&publiceventsv1.ReservationClaimRequestedEvent{
		EventId:       eventID(metadata),
		CopyId:        event.CopyID,
		ReservationId: event.ReservationID,
		LoanId:        event.LoanID,
		PatronId:      event.PatronID,
		ClaimedAt:     event.ClaimedAt,
	})
	if err != nil {
		return err
	}
	return w.write(ctx, tx, publiceventsv1.TopicReservationClaimRequestedV1, payload, metadata)
}

func (w *OutboxWriter) writeLateFeeAssessed(ctx context.Context, tx pgx.Tx, event domainv1.LateFeeAssessed, metadata map[string]string) error {
	payload, err := proto.Marshal(&publiceventsv1.LateFeeAssessedEvent{
		EventId:    eventID(metadata),
		PatronId:   event.PatronID,
		LoanId:     event.LoanID,
		CopyId:     event.CopyID,
		LateDays:   event.LateDays,
		FeeCents:   event.FeeCents,
		AssessedAt: event.AssessedAt,
	})
	if err != nil {
		return err
	}
	return w.write(ctx, tx, publiceventsv1.TopicLateFeeAssessedV1, payload, metadata)
}

func (w *OutboxWriter) write(ctx context.Context, tx pgx.Tx, topic string, payload []byte, metadata map[string]string) error {
	sqlPublisher, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{SchemaAdapter: NewSingleTableSchema()},
		w.logger,
	)
	if err != nil {
		return err
	}
	publisher := forwarder.NewPublisher(sqlPublisher, forwarder.PublisherConfig{
		ForwarderTopic: ForwarderTopic,
	})
	msg := message.NewMessage(eventID(metadata), payload)
	msg.SetContext(ctx)
	for key, value := range metadata {
		msg.Metadata.Set(key, value)
	}
	if msg.Metadata.Get("event_id") == "" {
		msg.Metadata.Set("event_id", msg.UUID)
	}
	if msg.Metadata.Get("trace_id") == "" {
		msg.Metadata.Set("trace_id", eventsalsa.TraceIDFromContext(ctx))
	}
	return publisher.Publish(topic, msg)
}

func eventID(metadata map[string]string) string {
	if id := metadata["event_id"]; id != "" {
		return id
	}
	return uuid.NewString()
}
