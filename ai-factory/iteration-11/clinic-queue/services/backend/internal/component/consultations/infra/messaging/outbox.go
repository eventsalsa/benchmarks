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

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
)

// BCName identifies the consultations bounded context on canonical messaging metadata.
const BCName = "consultations"

// OutboxWriter writes PII-minimized Protobuf integration contracts inside the caller's pgx.Tx.
type OutboxWriter struct{}

// PublishConsultationCompleted inserts a consultations.integration.consultation_completed.v1 outbox row atomically.
func (w OutboxWriter) PublishConsultationCompleted(ctx context.Context, tx pgx.Tx, ev *eventsv1.ConsultationCompleted) error {
	payload, err := proto.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal ConsultationCompleted: %w", err)
	}
	msgUUID := uuid.New().String()
	meta := make(message.Metadata)
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        "ConsultationCompleted",
		BC:          BCName,
		ContentType: messaging.ContentTypeProtobuf,
		EventID:     ev.GetEventId(),
		CausationID: ev.GetEventId(),
		Encryption:  messaging.EncryptionNone,
	}
	if err := env.ApplyToMap(meta); err != nil {
		return err
	}
	meta["target_topic"] = eventsv1.TopicConsultationCompleted

	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO consultations.outbox_messages ("uuid", "payload", "metadata")
		VALUES ($1, $2, $3::json)
	`, msgUUID, payload, string(metaJSON))
	return err
}
