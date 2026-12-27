// Package messaging handles consultations' transactional SQL outbox and NATS JetStream forwarder.
package messaging

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	consultationseventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
)

// OutboxTable is the migration-owned Watermill SQL outbox table for consultations.
const OutboxTable = "consultations.outbox"

// OutboxOffsetsTable is the migration-owned Watermill SQL offsets table for consultations.
const OutboxOffsetsTable = "consultations.outbox_offsets"

// ForwarderTopic is the internal Watermill SQL topic polled by the forwarder.
const ForwarderTopic = "consultations_outbox_forwarder"

// ForwarderConsumerGroup uniquely identifies consultations' outbox forwarder cursor.
const ForwarderConsumerGroup = "consultations_outbox_forwarder_v1"

// TextMetadataSchema adapts watermill-sql/v4 DefaultPostgreSQLSchema for BYTEA payloads
// and pgx.QueryExecModeExec text JSON metadata encoding.
type TextMetadataSchema struct {
	watermillsql.DefaultPostgreSQLSchema
}

// NewOutboxSchema returns the consultations BYTEA outbox schema adapter.
func NewOutboxSchema() TextMetadataSchema {
	return TextMetadataSchema{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(string) string { return OutboxTable },
			GeneratePayloadType:       func(string) string { return "BYTEA" },
		},
	}
}

// NewOutboxOffsetsAdapter returns the offsets adapter pointing to consultations.outbox_offsets.
func NewOutboxOffsetsAdapter() watermillsql.DefaultPostgreSQLOffsetsAdapter {
	return watermillsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(string) string { return OutboxOffsetsTable },
	}
}

// InsertQuery converts marshaled []byte JSON metadata arguments into string so pgx encodes text.
func (s TextMetadataSchema) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	q, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return watermillsql.Query{}, err
	}
	for i := 2; i < len(q.Args); i += 3 {
		if b, ok := q.Args[i].([]byte); ok {
			q.Args[i] = string(b)
		}
	}
	return q, nil
}

// WatermillOutboxWriter publishes Protobuf integration events into consultations.outbox atomically.
type WatermillOutboxWriter struct {
	schema TextMetadataSchema
	logger watermill.LoggerAdapter
}

// NewWatermillOutboxWriter constructs a WatermillOutboxWriter.
func NewWatermillOutboxWriter(logger watermill.LoggerAdapter) *WatermillOutboxWriter {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	return &WatermillOutboxWriter{
		schema: NewOutboxSchema(),
		logger: logger,
	}
}

// PublishReferralRequested writes consultations.integration.referral_requested.v1 (zero PII — never referral_notes)
// into consultations.outbox atomically inside tx.
func (w *WatermillOutboxWriter) PublishReferralRequested(
	ctx context.Context,
	tx pgx.Tx,
	consultationID, queueEntryID, patientID, referralSpecialty, requestedBy string,
	requestedAt time.Time,
) error {
	eventID := uuid.NewString()
	pb := &consultationseventsv1.ReferralRequestedIntegrationEvent{
		EventId:           eventID,
		ConsultationId:    consultationID,
		QueueEntryId:      queueEntryID,
		PatientId:         patientID,
		ReferralSpecialty: referralSpecialty,
		RequestedBy:       requestedBy,
		RequestedAt:       timestamppb.New(requestedAt.UTC()),
	}
	return w.publish(ctx, tx, public.TopicReferralRequestedV1, eventID, "ReferralRequested", patientID, pb)
}

func (w *WatermillOutboxWriter) publish(
	ctx context.Context,
	tx pgx.Tx,
	topic, eventID, eventType, patientID string,
	pb proto.Message,
) error {
	payload, err := proto.Marshal(pb)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", topic, err)
	}

	sqlPub, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{
			SchemaAdapter:        w.schema,
			AutoInitializeSchema: false,
		},
		w.logger,
	)
	if err != nil {
		return fmt.Errorf("create sql outbox publisher: %w", err)
	}

	fwdPub := forwarder.NewPublisher(sqlPub, forwarder.PublisherConfig{
		ForwarderTopic: ForwarderTopic,
	})

	msg := message.NewMessage(eventID, payload)
	msg.SetContext(context.WithoutCancel(ctx))

	obs, _ := cqrs.ObservabilityFromContext(ctx)
	traceID := obs.TraceID
	if traceID == "" {
		traceID = eventID
	}
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        eventType,
		BC:          "consultations",
		ContentType: messaging.ContentTypeProtobuf,
		EventID:     eventID,
		TraceID:     traceID,
		CausationID: obs.CommandID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := env.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply messaging envelope metadata: %w", err)
	}
	// Stamp opaque patient_id (zero PII) so reception.dlq_entries preserves subject_id for GDPR scrubbing.
	if patientID != "" {
		msg.Metadata.Set("patient_id", patientID)
	}
	return fwdPub.Publish(topic, msg)
}
