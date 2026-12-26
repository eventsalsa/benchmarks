package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"uuid"

	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// BCName identifies the reception bounded context on canonical messaging metadata.
const BCName = "reception"

// OutboxWriter writes PII-minimized Protobuf integration contracts inside the caller's pgx.Tx.
type OutboxWriter struct{}

// PublishPatientCalled inserts a reception.integration.patient_called.v1 outbox row atomically.
func (w OutboxWriter) PublishPatientCalled(ctx context.Context, tx pgx.Tx, ev *eventsv1.PatientCalled) error {
	return insertOutbox(ctx, tx, eventsv1.TopicPatientCalled, ev.GetEventId(), "PatientCalled", ev)
}

// PublishPatientErased inserts a reception.integration.patient_erased.v1 outbox row atomically.
func (w OutboxWriter) PublishPatientErased(ctx context.Context, tx pgx.Tx, ev *eventsv1.PatientErased) error {
	return insertOutbox(ctx, tx, eventsv1.TopicPatientErased, ev.GetEventId(), "PatientErased", ev)
}

func insertOutbox(ctx context.Context, tx pgx.Tx, topic, eventID, msgType string, pb proto.Message) error {
	payload, err := proto.Marshal(pb)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", msgType, err)
	}
	msgUUID := uuid.New().String()
	meta := make(message.Metadata)
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        msgType,
		BC:          BCName,
		ContentType: messaging.ContentTypeProtobuf,
		EventID:     eventID,
		CausationID: eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := env.ApplyToMap(meta); err != nil {
		return err
	}
	meta["target_topic"] = topic

	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO reception.outbox_messages ("uuid", "payload", "metadata")
		VALUES ($1, $2, $3::json)
	`, msgUUID, payload, string(metaJSON))
	return err
}
