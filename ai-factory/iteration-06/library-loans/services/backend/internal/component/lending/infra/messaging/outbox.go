package messaging

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
	lendingpersistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

const (
	OutboxTopic         = "lending_outbox"
	OutboxConsumerGroup = "lending-outbox-forwarder"
)

type OutboxWriter struct {
	logger watermill.LoggerAdapter
}

var _ lendingpersistence.OutboxWriter = (*OutboxWriter)(nil)

func NewOutboxWriter(logger watermill.LoggerAdapter) *OutboxWriter {
	return &OutboxWriter{logger: logger}
}

func (w *OutboxWriter) Enqueue(
	ctx context.Context,
	tx pgx.Tx,
	aggregate domain.Copy,
	events []domain.Event,
) error {
	if len(events) == 0 {
		return nil
	}
	sqlPublisher, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{SchemaAdapter: NewJSONSchemaAdapter()},
		w.logger,
	)
	if err != nil {
		return fmt.Errorf("create sql outbox publisher: %w", err)
	}
	publisher := forwarder.NewPublisher(sqlPublisher, forwarder.PublisherConfig{
		ForwarderTopic: OutboxTopic,
		Marshaler:      forwarder.DefaultMarshaler{},
	})

	traceID := resolveTraceID(ctx)
	extraMetadata := MessageMetadataFromContext(ctx)
	for _, event := range events {
		topic, pbMessage, marshalErr := marshalIntegrationEvent(event)
		if marshalErr != nil {
			return marshalErr
		}
		payload, marshalErr := proto.Marshal(pbMessage)
		if marshalErr != nil {
			return fmt.Errorf("marshal %s integration event: %w", topic, marshalErr)
		}
		eventID := uuid.NewString()
		msg := message.NewMessage(eventID, payload)
		msg.Metadata.Set("event_id", eventID)
		msg.Metadata.Set("trace_id", traceID)
		msg.Metadata.Set("aggregate_version", strconv.FormatInt(aggregate.Version, 10))
		for key, value := range extraMetadata {
			msg.Metadata.Set(key, value)
		}
		msg.SetContext(ctx)
		if publishErr := publisher.Publish(topic, msg); publishErr != nil {
			return fmt.Errorf("enqueue %s to outbox: %w", topic, publishErr)
		}
	}
	return nil
}

func NewForwarder(
	router *message.Router,
	publisher message.Publisher,
	pool *pgxpool.Pool,
	logger watermill.LoggerAdapter,
) (*forwarder.Forwarder, error) {
	subscriber, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(pool),
		watermillsql.SubscriberConfig{
			ConsumerGroup:    OutboxConsumerGroup,
			PollInterval:     50 * time.Millisecond,
			ResendInterval:   100 * time.Millisecond,
			RetryInterval:    100 * time.Millisecond,
			SchemaAdapter:    NewJSONSchemaAdapter(),
			OffsetsAdapter:   NewOffsetsAdapter(),
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create outbox subscriber: %w", err)
	}
	fwd, err := forwarder.NewForwarder(subscriber, publisher, logger, forwarder.Config{
		ForwarderTopic: OutboxTopic,
		HandlerName:    "lending_outbox_forwarder",
		Router:         router,
		Marshaler:      forwarder.DefaultMarshaler{},
	})
	if err != nil {
		return nil, fmt.Errorf("create outbox forwarder: %w", err)
	}
	return fwd, nil
}

func resolveTraceID(ctx context.Context) string {
	obs, ok := cqrs.ObservabilityFromContext(ctx)
	if ok && obs.TraceID != "" {
		return obs.TraceID
	}
	if ok && obs.CommandID != "" {
		return obs.CommandID
	}
	return uuid.NewString()
}

func marshalIntegrationEvent(event domain.Event) (string, proto.Message, error) {
	switch typed := event.(type) {
	case eventsv1.CopyRegistered:
		return publicevents.TopicCopyRegistered, &publicevents.CopyRegistered{
			CopyId:       typed.CopyID,
			Title:        typed.Title,
			Isbn:         typed.ISBN,
			RegisteredAt: typed.RegisteredAt,
		}, nil
	case eventsv1.CopyCheckedOut:
		return publicevents.TopicCopyCheckedOut, &publicevents.CopyCheckedOut{
			CopyId:       typed.CopyID,
			LoanId:       typed.LoanID,
			PatronId:     typed.PatronID,
			CheckedOutAt: typed.CheckedOutAt,
			DueAt:        typed.DueAt,
		}, nil
	case eventsv1.LoanReturned:
		return publicevents.TopicLoanReturned, &publicevents.LoanReturned{
			CopyId:     typed.CopyID,
			LoanId:     typed.LoanID,
			PatronId:   typed.PatronID,
			ReturnedAt: typed.ReturnedAt,
			Overdue:    typed.Overdue,
		}, nil
	case eventsv1.LateFeeAssessed:
		return publicevents.TopicLateFeeAssessed, &publicevents.LateFeeAssessed{
			CopyId:      typed.CopyID,
			LoanId:      typed.LoanID,
			PatronId:    typed.PatronID,
			DaysOverdue: typed.DaysOverdue,
			AmountCents: typed.AmountCents,
			AssessedAt:  typed.AssessedAt,
		}, nil
	case eventsv1.CopyReserved:
		return publicevents.TopicCopyReserved, &publicevents.CopyReserved{
			CopyId:        typed.CopyID,
			ReservationId: typed.ReservationID,
			PatronId:      typed.PatronID,
			QueuePosition: typed.QueuePosition,
			ReservedAt:    typed.ReservedAt,
		}, nil
	case eventsv1.ReservationCancelled:
		return publicevents.TopicReservationCancelled, &publicevents.ReservationCancelled{
			CopyId:        typed.CopyID,
			ReservationId: typed.ReservationID,
			PatronId:      typed.PatronID,
			CancelledAt:   typed.CancelledAt,
		}, nil
	case eventsv1.ReservationReady:
		return publicevents.TopicReservationReady, &publicevents.ReservationReady{
			CopyId:        typed.CopyID,
			ReservationId: typed.ReservationID,
			PatronId:      typed.PatronID,
			ReadyAt:       typed.ReadyAt,
		}, nil
	default:
		return "", nil, fmt.Errorf("unsupported domain event %T", event)
	}
}
