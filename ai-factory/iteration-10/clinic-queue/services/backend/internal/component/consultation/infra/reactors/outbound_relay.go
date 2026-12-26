package reactors

import (
	"context"
	"fmt"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/clinic-queue/backend/internal/component/consultation/domain/events/v1"
	"github.com/clinic-queue/backend/internal/component/consultation/infra/persistence"
	pubEvents "github.com/clinic-queue/backend/internal/component/consultation/public/events"
)

// OutboundRelay publishes consultation integration contracts onto Watermill/NATS.
type OutboundRelay struct {
	pool      *pgxpool.Pool
	crypto    *persistence.CryptoDeps
	fc        *persistence.Codec[*persistence.SessionCache]
	publisher message.Publisher
}

func NewOutboundRelay(
	pool *pgxpool.Pool,
	crypto *persistence.CryptoDeps,
	fc *persistence.Codec[*persistence.SessionCache],
	publisher message.Publisher,
) *OutboundRelay {
	return &OutboundRelay{
		pool:      pool,
		crypto:    crypto,
		fc:        fc,
		publisher: publisher,
	}
}

func (r *OutboundRelay) Name() string { return "consultation.outbound_relay" }

func (r *OutboundRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	sc := r.crypto.NewSessionCache(r.pool)
	defer sc.Close()

	ev, err := r.fc.Decode(ctx, sc, pe)
	if err != nil {
		return failure.Retryable(fmt.Errorf("consultation relay decode %s: %w", pe.EventType, err))
	}

	e, ok := ev.(v1.ConsultationRecorded)
	if !ok {
		return nil
	}

	msgID := pe.EventID.String()
	contract := &pubEvents.ConsultationRecordedV1{
		EventId:        msgID,
		ConsultationId: e.ConsultationID.String(),
		EntryId:        e.EntryID.String(),
		PatientId:      e.PatientID.String(),
		ClinicianId:    e.ClinicianID,
		RecordedAt:     timestamppb.New(e.RecordedAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return failure.Permanent(err)
	}
	msg := message.NewMessage(msgID, payload)
	msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
	msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
	msg.Metadata.Set(messaging.MetaType, pubEvents.TopicConsultationRecordedV1)
	msg.Metadata.Set(messaging.MetaBC, pubEvents.BoundedContext)
	msg.Metadata.Set(messaging.MetaContentType, string(messaging.ContentTypeProtobuf))
	msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
	msg.Metadata.Set(messaging.MetaEventID, msgID)
	if pe.TraceID.Valid {
		msg.Metadata.Set(messaging.MetaTraceID, pe.TraceID.String)
	}
	if pe.CausationID.Valid {
		msg.Metadata.Set(messaging.MetaCausationID, pe.CausationID.String)
	}
	if err := r.publisher.Publish(pubEvents.TopicConsultationRecordedV1, msg); err != nil {
		return failure.Retryable(fmt.Errorf("consultation relay publish: %w", err))
	}
	return nil
}
